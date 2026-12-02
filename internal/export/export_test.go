package export

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestBuildArgs(t *testing.T) {
	o := DefaultOptions("in/song.mp3", "out/song_mad.mp4")
	args := BuildArgs(o)
	for _, want := range [][]string{
		{"-f", "rawvideo"}, {"-pix_fmt", "rgba"}, {"-s", "1280x720"}, {"-r", "30"},
		{"-i", "pipe:0"}, {"-i", absPath("in/song.mp3")}, {"-c:v", "libx264"}, {"-c:a", "aac"},
	} {
		if !containsSeq(args, want) {
			t.Errorf("引数に %v がありません: %v", want, args)
		}
	}
	if args[len(args)-1] != absPath("out/song_mad.mp4") {
		t.Errorf("最後の引数が保存先ではありません: %v", args)
	}
	// 映像（pipe:0）が先、音声が後の入力になる。
	if slices.Index(args, "pipe:0") > slices.Index(args, absPath("in/song.mp3")) {
		t.Errorf("入力の順序が違います: %v", args)
	}
}

func containsSeq(args, seq []string) bool {
	for i := 0; i+len(seq) <= len(args); i++ {
		if slices.Equal(args[i:i+len(seq)], seq) {
			return true
		}
	}
	return false
}

func TestOutputPath(t *testing.T) {
	tests := []struct {
		name, audio, out, want string
	}{
		{"out 指定", "a/song.mp3", "x/y.mp4", "x/y.mp4"},
		{"既定", filepath.Join("a", "song.mp3"), "", filepath.Join("a", "song_mad.mp4")},
		{"拡張子 wav", filepath.Join("a", "My Song.wav"), "", filepath.Join("a", "My Song_mad.mp4")},
		{"カレント", "song.mp3", "", "song_mad.mp4"},
		{"ドット入り", filepath.Join("a", "v1.2.mp3"), "", filepath.Join("a", "v1.2_mad.mp4")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := OutputPath(tt.audio, tt.out); got != tt.want {
				t.Errorf("OutputPath = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestTotalFrames(t *testing.T) {
	tests := []struct {
		d    time.Duration
		fps  int
		want int
	}{
		{0, 30, 0},
		{time.Second, 30, 30},
		{1500 * time.Millisecond, 30, 45},
		{time.Second + time.Nanosecond, 30, 31},
		{time.Second, 0, 0},
		{-time.Second, 30, 0},
	}
	for _, tt := range tests {
		if got := TotalFrames(tt.d, tt.fps); got != tt.want {
			t.Errorf("TotalFrames(%v, %d) = %d, want %d", tt.d, tt.fps, got, tt.want)
		}
	}
}

func TestFrameTime(t *testing.T) {
	if got := FrameTime(30, 30); got != time.Second {
		t.Errorf("FrameTime(30, 30) = %v", got)
	}
	if got := FrameTime(1, 30); got != time.Second/30 {
		t.Errorf("FrameTime(1, 30) = %v", got)
	}
	if got := FrameTime(1, 0); got != 0 {
		t.Errorf("FrameTime(1, 0) = %v", got)
	}
}

func TestValidate(t *testing.T) {
	ok := DefaultOptions("a.mp3", "a_mad.mp4")
	tests := []struct {
		name   string
		modify func(*Options)
		wantOK bool
	}{
		{"正常", func(*Options) {}, true},
		{"音楽なし", func(o *Options) { o.AudioPath = "" }, false},
		{"保存先なし", func(o *Options) { o.OutPath = "" }, false},
		{"幅 0", func(o *Options) { o.Width = 0 }, false},
		{"奇数の高さ", func(o *Options) { o.Height = 721 }, false},
		{"FPS 0", func(o *Options) { o.FPS = 0 }, false},
		{"保存先が音楽と同じ", func(o *Options) { o.OutPath = "./a.mp3" }, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			o := ok
			tt.modify(&o)
			if err := o.Validate(); (err == nil) != tt.wantOK {
				t.Errorf("Validate() = %v, wantOK %v", err, tt.wantOK)
			}
		})
	}
}

func TestErrFFmpegNotFoundHasInstallHint(t *testing.T) {
	if !strings.Contains(ErrFFmpegNotFound.Error(), "インストール") {
		t.Errorf("インストール方法がありません: %v", ErrFFmpegNotFound)
	}
}

func TestFindFFmpegMissing(t *testing.T) {
	t.Setenv("PATH", t.TempDir()) // 空のフォルダだけ
	if _, err := FindFFmpeg(); !errors.Is(err, ErrFFmpegNotFound) {
		t.Errorf("err = %v, want ErrFFmpegNotFound", err)
	}
}

// fakeFFmpeg は PATH の先頭に置く、標準入力を読み切り、最後の引数（保存先）へ受け取ったバイト数を書く偽の ffmpeg を作る。
func fakeFFmpeg(t *testing.T, script string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("シェルスクリプトの偽 ffmpeg は Windows では使えない")
	}
	p := filepath.Join(t.TempDir(), "ffmpeg")
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"+script), 0o700); err != nil { //nolint:gosec // テスト用の実行ファイル
		t.Fatal(err)
	}
	t.Setenv("PATH", filepath.Dir(p)+string(os.PathListSeparator)+os.Getenv("PATH"))
	return p
}

func smallOptions(t *testing.T) Options {
	t.Helper()
	return Options{AudioPath: "in.mp3", OutPath: filepath.Join(t.TempDir(), "o.mp4"), Width: 2, Height: 2, FPS: 30}
}

func TestSessionFinish(t *testing.T) {
	fakeFFmpeg(t, `for last; do :; done; cat | wc -c > "$last"`)
	o := smallOptions(t)
	s, err := Start(o)
	if err != nil {
		t.Fatal(err)
	}
	for range 3 {
		if err := s.WriteFrame(make([]byte, 2*2*4)); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Finish(); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(o.OutPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(got)) != "48" {
		t.Errorf("ffmpeg が受け取ったバイト数 = %q, want 48", got)
	}
}

func TestSessionWriteFrameSize(t *testing.T) {
	fakeFFmpeg(t, `cat >/dev/null`)
	s, err := Start(smallOptions(t))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Abort()
	if err := s.WriteFrame(make([]byte, 3)); err == nil {
		t.Error("サイズの違うフレームがエラーになりません")
	}
}

func TestSessionAbortRemovesFile(t *testing.T) {
	fakeFFmpeg(t, `for last; do :; done; echo partial > "$last"; cat >/dev/null`)
	o := smallOptions(t)
	s, err := Start(o)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.WriteFrame(make([]byte, 16)); err != nil {
		t.Fatal(err)
	}
	// 偽 ffmpeg が出力ファイルを作るのを待つ。
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(o.OutPath); err == nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	s.Abort()
	s.Abort() // 二重に呼んでもよい
	if _, err := os.Stat(o.OutPath); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("途中のファイルが残っています: %v", err)
	}
}

func TestSessionFinishFailure(t *testing.T) {
	fakeFFmpeg(t, `for last; do :; done; echo partial > "$last"; cat >/dev/null; echo boom >&2; exit 1`)
	o := smallOptions(t)
	s, err := Start(o)
	if err != nil {
		t.Fatal(err)
	}
	err = s.Finish()
	if err == nil || !strings.Contains(err.Error(), "boom") {
		t.Errorf("err = %v, want ffmpeg の標準エラーを含むエラー", err)
	}
	if _, err := os.Stat(o.OutPath); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("失敗時に途中のファイルが残っています: %v", err)
	}
}

func TestStartRejectsInvalidOptions(t *testing.T) {
	if _, err := Start(Options{}); err == nil {
		t.Error("不正な設定がエラーになりません")
	}
}

// ffmpeg が無い環境ではスキップする。実際に mp4 を作れることを確認する。
func TestRealFFmpeg(t *testing.T) {
	if _, err := FindFFmpeg(); err != nil {
		t.Skip("ffmpeg が PATH に無いためスキップ")
	}
	dir := t.TempDir()
	wav := filepath.Join(dir, "a.wav")
	gen := []string{"-f", "lavfi", "-i", "sine=frequency=440:duration=1", wav}
	if out, err := runCmd("ffmpeg", gen...); err != nil {
		t.Skipf("テスト用の音声を作れないためスキップ: %v: %s", err, out)
	}
	o := Options{AudioPath: wav, OutPath: filepath.Join(dir, "o.mp4"), Width: 64, Height: 64, FPS: 10}
	s, err := Start(o)
	if err != nil {
		t.Fatal(err)
	}
	for range TotalFrames(time.Second, o.FPS) {
		if err := s.WriteFrame(make([]byte, 64*64*4)); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Finish(); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(o.OutPath); err != nil || fi.Size() == 0 {
		t.Errorf("mp4 ができていません: %v", err)
	}
}

func runCmd(name string, args ...string) (string, error) {
	out, err := exec.Command(name, args...).CombinedOutput() //nolint:gosec // テストで PATH 上の ffmpeg を呼ぶ
	return string(out), err
}

func TestBuildArgsDashPrefixedPath(t *testing.T) {
	args := BuildArgs(DefaultOptions("-a.mp3", "-out.mp4"))
	if last := args[len(args)-1]; !filepath.IsAbs(last) {
		t.Errorf("保存先が絶対パスではありません: %q", last)
	}
	if slices.Contains(args, "-out.mp4") || slices.Contains(args, "-a.mp3") {
		t.Errorf("'-' 始まりのパスがそのまま渡されています: %v", args)
	}
}
