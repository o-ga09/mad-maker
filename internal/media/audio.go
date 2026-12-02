package media

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2/audio/mp3"
	"github.com/hajimehoshi/ebiten/v2/audio/wav"
)

// 対応するサンプルレート。audio.Context と合わせる。
const (
	SampleRate44100 = 44100
	SampleRate48000 = 48000
)

const (
	bytesPerSample = 2                         // 16bit
	channels       = 2                         // Ebitengine のデコーダーは常にステレオで返す
	bytesPerFrame  = bytesPerSample * channels // 1 サンプル時点あたりのバイト数
)

// Audio はデコード済みの音楽。PCM は 16bit リトルエンディアンのステレオ。
type Audio struct {
	// PCM はデコード結果。audio.Context.NewPlayerFromBytes にそのまま渡せる。
	PCM []byte
	// SampleRate は PCM のサンプルレート（Hz）。
	SampleRate int
}

// DecodeAudio は path の .mp3 / .wav（大文字小文字を区別しない）をデコードする。
// sampleRate は 44100 または 48000 で、元のレートと違う場合は変換される。
// 対応していない形式や壊れたファイルはエラーを返す。
func DecodeAudio(path string, sampleRate int) (a *Audio, err error) {
	if sampleRate != SampleRate44100 && sampleRate != SampleRate48000 {
		return nil, fmt.Errorf("decode audio %q: unsupported sample rate %d", path, sampleRate)
	}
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

	var r io.Reader
	switch ext {
	case ".mp3":
		r, err = mp3.DecodeWithSampleRate(sampleRate, f)
	case ".wav":
		r, err = wav.DecodeWithSampleRate(sampleRate, f)
	}
	if err != nil {
		return nil, fmt.Errorf("decode audio %q: %w", path, err)
	}
	pcm, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("decode audio %q: %w", path, err)
	}
	if len(pcm) == 0 {
		return nil, fmt.Errorf("decode audio %q: %w", path, ErrEmptyAudio)
	}
	return &Audio{PCM: pcm, SampleRate: sampleRate}, nil
}

// ErrEmptyAudio はデコード結果にサンプルが 1 つもないときに返る。
var ErrEmptyAudio = errors.New("no audio samples")

// Duration は曲の長さを返す。
func (a *Audio) Duration() time.Duration {
	frames := len(a.PCM) / bytesPerFrame
	return time.Duration(frames) * time.Second / time.Duration(a.SampleRate)
}

// MonoSamples は左右の平均をとったモノラルのサンプル列（-1〜1）を返す。
func (a *Audio) MonoSamples() []float32 {
	n := len(a.PCM) / bytesPerFrame
	pcm := make([]int16, n*channels)
	// 入力は bytesPerFrame の倍数に切り詰めているので、メモリ上の読み出しは失敗しない。
	_ = binary.Read(bytes.NewReader(a.PCM[:n*bytesPerFrame]), binary.LittleEndian, pcm)
	out := make([]float32, n)
	for i := range out {
		out[i] = (float32(pcm[2*i]) + float32(pcm[2*i+1])) / (2 * 32768)
	}
	return out
}
