package media

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/audio"
	_ "github.com/egoist/mygo/audio/mp3" // .mp3 のデコーダーを登録する（WAV は audio に組み込み）
)

// maxChannels は保持するチャンネル数。MyGo の再生は先頭の 2 チャンネル（ステレオ）までを扱う。
const maxChannels = 2

// Audio はデコード済みの音楽。元のサンプルレートのまま持ち、再生時の変換は再生側（MyGo の audio）に任せる。
type Audio struct {
	// Samples はインターリーブの float32 サンプル（-1〜1 を想定）。1 サンプル時点あたり Channels 個。
	Samples []float32
	// Channels は 1（モノラル）または 2（ステレオ）。
	Channels int
	// SampleRate は元のサンプルレート（Hz）。
	SampleRate int
}

// DecodeAudio は path の .mp3 / .wav（大文字小文字を区別しない）をデコードする。
// サンプルレートは変換せず元のまま持つ（MyGo の再生側が出力に合わせて変換する）。
// 対応していない形式や壊れたファイルはエラーを返す。
func DecodeAudio(path string) (a *Audio, err error) {
	ext := strings.ToLower(filepath.Ext(path))
	if ext != ".mp3" && ext != ".wav" {
		return nil, fmt.Errorf("decode audio %q: unsupported extension %q", path, ext)
	}

	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return nil, fmt.Errorf("open audio %q: %w", path, err)
	}
	defer func() {
		if cerr := root.Close(); cerr != nil && err == nil {
			a, err = nil, fmt.Errorf("close audio dir of %q: %w", path, cerr)
		}
	}()
	f, err := root.Open(filepath.Base(path))
	if err != nil {
		return nil, fmt.Errorf("open audio %q: %w", path, err)
	}
	defer func() {
		if cerr := f.Close(); cerr != nil && err == nil {
			a, err = nil, fmt.Errorf("close audio %q: %w", path, cerr)
		}
	}()

	d, _, err := audio.NewDecoder(f)
	if err != nil {
		return nil, fmt.Errorf("decode audio %q: %w", path, err)
	}
	a, err = readAll(d)
	if err != nil {
		return nil, fmt.Errorf("decode audio %q: %w", path, err)
	}
	return a, nil
}

// readAll は d を最後まで読む。3 チャンネル以上は先頭の 2 チャンネルだけ残す。
func readAll(d audio.Decoder) (*Audio, error) {
	ch, rate := d.Channels(), d.SampleRate()
	if ch < 1 || rate <= 0 {
		return nil, errors.New("invalid channels or sample rate")
	}
	keep := min(ch, maxChannels)
	var samples []float32
	if n := d.Len(); n > 0 {
		// ヘッダーの長さは信用しきれないので、確保する量には上限を置く。
		samples = make([]float32, 0, min(n, 1<<24)*int64(keep))
	}
	buf := make([]float32, 4096/ch*ch)
	for {
		n, err := d.Read(buf)
		n -= n % ch
		for i := 0; i < n; i += ch {
			samples = append(samples, buf[i:i+keep]...)
		}
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		if n == 0 {
			return nil, io.ErrNoProgress
		}
	}
	if len(samples) == 0 {
		return nil, ErrEmptyAudio
	}
	return &Audio{Samples: samples, Channels: keep, SampleRate: rate}, nil
}

// ErrEmptyAudio はデコード結果にサンプルが 1 つもないときに返る。
var ErrEmptyAudio = errors.New("no audio samples")

// Frames は 1 チャンネルあたりのサンプル数。
func (a *Audio) Frames() int { return len(a.Samples) / a.Channels }

// Duration は曲の長さを返す。
func (a *Audio) Duration() time.Duration {
	return time.Duration(a.Frames()) * time.Second / time.Duration(a.SampleRate)
}

// MonoSamples は全チャンネルの平均をとったモノラルのサンプル列（-1〜1）を返す。範囲外の値は端に丸める。
func (a *Audio) MonoSamples() []float32 {
	n := a.Frames()
	out := make([]float32, n)
	for i := range out {
		var sum float32
		for c := 0; c < a.Channels; c++ {
			sum += a.Samples[i*a.Channels+c]
		}
		out[i] = min(max(sum/float32(a.Channels), -1), 1)
	}
	return out
}

// NewPlayer は再生用の paused な audio.Player を返す。デコード済みのサンプルを共有するので、ファイルは開き直さない。
// 返した Player はサンプルを書き換えない。Audio のサンプルを変更しないこと。
func (a *Audio) NewPlayer() *audio.Player {
	return audio.NewSound(a.SampleRate, a.Channels, a.Samples).NewPlayer()
}
