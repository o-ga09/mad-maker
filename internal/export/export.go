// Package export は ffmpeg を外部コマンドとして呼び出し、フレームと音楽から mp4 を書き出す。
// Ebitengine には依存しない。フレームの描画は呼び出し側が行い、raw RGBA として渡す。
package export

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// 書き出しの既定値。
const (
	DefaultWidth  = 1280
	DefaultHeight = 720
	DefaultFPS    = 30
)

// ErrFFmpegNotFound は ffmpeg が PATH に見つからないときのエラー。
var ErrFFmpegNotFound = errors.New("ffmpeg が見つかりません。mp4 の書き出しには ffmpeg が必要です。" +
	"インストールして PATH を通してください（macOS: brew install ffmpeg / Ubuntu・Debian: sudo apt install ffmpeg / " +
	"Windows: winget install ffmpeg、または https://ffmpeg.org/download.html から入手）")

// Options は書き出しの設定。
type Options struct {
	AudioPath string // 元の音楽ファイル。ffmpeg の入力へ直接渡す
	OutPath   string
	Width     int
	Height    int
	FPS       int
}

// DefaultOptions は既定の解像度とフレームレートで Options を作る。
func DefaultOptions(audioPath, outPath string) Options {
	return Options{AudioPath: audioPath, OutPath: outPath, Width: DefaultWidth, Height: DefaultHeight, FPS: DefaultFPS}
}

// Validate は設定が書き出せる値かを検査する。
func (o Options) Validate() error {
	switch {
	case o.AudioPath == "":
		return errors.New("音楽ファイルが指定されていません")
	case o.OutPath == "":
		return errors.New("保存先が指定されていません")
	case o.Width <= 0 || o.Height <= 0:
		return fmt.Errorf("解像度が正しくありません: %dx%d", o.Width, o.Height)
	case o.Width%2 != 0 || o.Height%2 != 0:
		return fmt.Errorf("H.264 では解像度を偶数にする必要があります: %dx%d", o.Width, o.Height)
	case o.FPS <= 0:
		return fmt.Errorf("フレームレートが正しくありません: %d", o.FPS)
	}
	if sameFile(o.AudioPath, o.OutPath) {
		return errors.New("保存先が音楽ファイルと同じです。別のファイルを指定してください")
	}
	return nil
}

func sameFile(a, b string) bool {
	absA, errA := filepath.Abs(a)
	absB, errB := filepath.Abs(b)
	if errA != nil || errB != nil {
		return filepath.Clean(a) == filepath.Clean(b)
	}
	return absA == absB
}

// OutputPath は保存先を返す。out が空なら音楽ファイルと同じフォルダの
// <音楽ファイル名（拡張子なし）>_mad.mp4 にする。
func OutputPath(audioPath, out string) string {
	if out != "" {
		return out
	}
	base := filepath.Base(audioPath)
	name := strings.TrimSuffix(base, filepath.Ext(base))
	return filepath.Join(filepath.Dir(audioPath), name+"_mad.mp4")
}

// TotalFrames は duration の長さの動画に必要なフレーム数（端数は切り上げ）を返す。
func TotalFrames(duration time.Duration, fps int) int {
	if duration <= 0 || fps <= 0 {
		return 0
	}
	frames := (int64(duration)*int64(fps) + int64(time.Second) - 1) / int64(time.Second)
	return int(frames)
}

// FrameTime は index 番目のフレームの動画内の時刻を返す。
func FrameTime(index, fps int) time.Duration {
	if fps <= 0 {
		return 0
	}
	return time.Duration(int64(index) * int64(time.Second) / int64(fps))
}

// BuildArgs は ffmpeg に渡す引数を組み立てる。映像は標準入力の raw RGBA、音声は音楽ファイル。
func BuildArgs(o Options) []string {
	return []string{
		"-y", "-hide_banner", "-loglevel", "error",
		"-f", "rawvideo", "-pix_fmt", "rgba",
		"-s", strconv.Itoa(o.Width) + "x" + strconv.Itoa(o.Height),
		"-r", strconv.Itoa(o.FPS),
		"-i", "pipe:0",
		"-i", absPath(o.AudioPath),
		"-map", "0:v:0", "-map", "1:a:0",
		"-c:v", "libx264", "-pix_fmt", "yuv420p",
		"-c:a", "aac",
		"-movflags", "+faststart",
		"-f", "mp4",
		absPath(o.OutPath),
	}
}

// absPath は "-" 始まりのパスが ffmpeg にオプションと解釈されないよう絶対パスにする。
func absPath(p string) string {
	if abs, err := filepath.Abs(p); err == nil {
		return abs
	}
	return p
}

// FindFFmpeg は PATH から ffmpeg を探す。無ければインストール方法を含む ErrFFmpegNotFound を返す。
func FindFFmpeg() (string, error) {
	p, err := exec.LookPath("ffmpeg")
	if err != nil {
		return "", ErrFFmpegNotFound
	}
	return p, nil
}

// Session は実行中の ffmpeg プロセス。WriteFrame を呼ぶ goroutine と Abort を呼ぶ goroutine は別でよい。
type Session struct {
	opts   Options
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stderr *bytes.Buffer

	closeOnce sync.Once
	done      chan struct{} // cmd.Wait() が終わると閉じる
	waitErr   error
	aborted   bool
	mu        sync.Mutex
}

// Start は PATH 上の ffmpeg を起動する。事前に FindFFmpeg で存在を確かめておくこと。
func Start(o Options) (*Session, error) {
	if err := o.Validate(); err != nil {
		return nil, fmt.Errorf("書き出しの設定が正しくありません: %w", err)
	}
	cmd := exec.Command("ffmpeg")
	cmd.Args = append(cmd.Args, BuildArgs(o)...)
	s := &Session{opts: o, cmd: cmd, stderr: &bytes.Buffer{}, done: make(chan struct{})}
	cmd.Stderr = &limitedWriter{buf: s.stderr, max: 8 << 10}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("ffmpeg の標準入力を開けません: %w", err)
	}
	s.stdin = stdin
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("ffmpeg を起動できません: %w", err)
	}
	go func() {
		s.waitErr = cmd.Wait()
		close(s.done)
	}()
	return s, nil
}

// WriteFrame は 1 フレーム分の raw RGBA（Width*Height*4 バイト）を ffmpeg へ渡す。
func (s *Session) WriteFrame(pix []byte) error {
	if want := s.opts.Width * s.opts.Height * 4; len(pix) != want {
		return fmt.Errorf("フレームのサイズが正しくありません: %d バイト（期待: %d バイト）", len(pix), want)
	}
	if _, err := s.stdin.Write(pix); err != nil {
		return fmt.Errorf("ffmpeg へフレームを渡せません: %w%s", err, s.stderrDetail())
	}
	return nil
}

// Finish は入力を閉じ、ffmpeg が書き出しを終えるのを待つ。失敗したときは途中のファイルを削除する。
func (s *Session) Finish() error {
	s.closeStdin()
	<-s.done
	s.mu.Lock()
	aborted := s.aborted
	s.mu.Unlock()
	if aborted {
		return errors.New("書き出しをキャンセルしました")
	}
	if s.waitErr != nil {
		s.removeOutput()
		return fmt.Errorf("ffmpeg が失敗しました: %w%s", s.waitErr, s.stderrDetail())
	}
	return nil
}

// Abort は ffmpeg を止め、途中のファイルを削除する。何度呼んでもよい。
func (s *Session) Abort() {
	s.mu.Lock()
	s.aborted = true
	s.mu.Unlock()
	s.closeStdin()
	if s.cmd.Process != nil {
		_ = s.cmd.Process.Kill() // すでに終了していても構わない
	}
	<-s.done
	s.removeOutput()
}

func (s *Session) closeStdin() {
	s.closeOnce.Do(func() { _ = s.stdin.Close() }) // 書き込み側の失敗は Finish / WriteFrame で拾う
}

func (s *Session) removeOutput() {
	if err := os.Remove(s.opts.OutPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		fmt.Fprintf(os.Stderr, "途中のファイルを削除できません: %v\n", err)
	}
}

func (s *Session) stderrDetail() string {
	// 実行中は stderr のコピー goroutine が書き込むので、終了を確認してから読む。
	// 書き込みの失敗直後は終了処理中のことがあるので、少しだけ待つ。
	select {
	case <-s.done:
	case <-time.After(500 * time.Millisecond):
		return ""
	}
	if s.stderr.Len() == 0 {
		return ""
	}
	return ": " + strings.TrimSpace(s.stderr.String())
}

// limitedWriter は先頭 max バイトだけ保持する（ffmpeg の出力で肥大しないように）。
type limitedWriter struct {
	buf *bytes.Buffer
	max int
}

func (w *limitedWriter) Write(p []byte) (int, error) {
	if room := w.max - w.buf.Len(); room > 0 {
		w.buf.Write(p[:min(room, len(p))])
	}
	return len(p), nil
}
