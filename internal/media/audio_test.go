package media

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/o-ga09/mad-maker/internal/beat"
)

// makeWAV は 16bit PCM の WAV を生成する。gen は i 番目のサンプル時点の値を返す。
func makeWAV(rate uint32, ch uint16, frames uint32, gen func(i int) int16) []byte {
	dataLen := uint32(ch) * frames * 2
	var b bytes.Buffer
	w := func(v any) { _ = binary.Write(&b, binary.LittleEndian, v) }
	b.WriteString("RIFF")
	w(36 + dataLen)
	b.WriteString("WAVEfmt ")
	w(uint32(16))
	w(uint16(1))
	w(ch)
	w(rate)
	w(rate * uint32(ch) * 2)
	w(ch * 2)
	w(uint16(16))
	b.WriteString("data")
	w(dataLen)
	for i := range int(frames) {
		for range ch {
			w(gen(i))
		}
	}
	return b.Bytes()
}

// sineGen は 440Hz の正弦波（振幅 amp）を返す gen。
func sineGen(rate uint32, amp float64) func(int) int16 {
	return func(i int) int16 {
		return int16(amp * 32767 * math.Sin(2*math.Pi*440*float64(i)/float64(rate)))
	}
}

func TestDecodeAudio_WAV(t *testing.T) {
	tests := []struct {
		name     string
		srcRate  uint32
		channels uint16
		seconds  float64
	}{
		{"44100 mono", 44100, 1, 0.5},
		{"48000 stereo", 48000, 2, 0.25},
		{"22050 mono は元のレートのまま", 22050, 1, 0.5},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			frames := uint32(float64(tt.srcRate) * tt.seconds)
			wavData := makeWAV(tt.srcRate, tt.channels, frames, sineGen(tt.srcRate, 0.5))
			path := filepath.Join(t.TempDir(), "a.WAV")
			if err := os.WriteFile(path, wavData, 0o600); err != nil {
				t.Fatal(err)
			}
			a, err := DecodeAudio(path)
			if err != nil {
				t.Fatal(err)
			}
			if a.SampleRate != int(tt.srcRate) {
				t.Errorf("SampleRate = %d, want %d（変換しない）", a.SampleRate, tt.srcRate)
			}
			want := time.Duration(tt.seconds * float64(time.Second))
			if d := a.Duration(); absDur(d-want) > 5*time.Millisecond {
				t.Errorf("Duration = %v, want about %v", d, want)
			}
			mono := a.MonoSamples()
			if len(mono) != int(frames) {
				t.Errorf("len(mono) = %d, want %d", len(mono), frames)
			}
			var peak float32
			for _, v := range mono {
				if v < -1 || v > 1 {
					t.Fatalf("sample %v out of range", v)
				}
				peak = max(peak, float32(math.Abs(float64(v))))
			}
			if peak < 0.4 || peak > 0.6 {
				t.Errorf("peak = %v, want about 0.5", peak)
			}
		})
	}
}

func absDur(d time.Duration) time.Duration {
	if d < 0 {
		return -d
	}
	return d
}

func TestMonoSamples_Mix(t *testing.T) {
	// 左 +0.5 / 右 -0.5 は打ち消し合い、左のみ +0.5 は 0.25 になる。
	a := &Audio{SampleRate: 44100, Channels: 2, Samples: []float32{0.5, -0.5, 0.5, 0}}
	got := a.MonoSamples()
	want := []float32{0, 0.25}
	if len(got) != len(want) {
		t.Fatalf("len = %d, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("[%d] = %v, want %v", i, got[i], want[i])
		}
	}
}

func TestDecodeAudio_Errors(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, data []byte) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, data, 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	good := makeWAV(44100, 1, 100, sineGen(44100, 0.5))
	tests := []struct {
		name string
		path string
	}{
		{"未対応の拡張子", write("a.ogg", good)},
		{"拡張子なし", write("noext", good)},
		{"壊れた wav", write("bad.wav", []byte("not a wav file at all"))},
		{"空の wav", write("empty.wav", nil)},
		{"壊れた mp3", write("bad.mp3", []byte("not an mp3 file at all"))},
		{"存在しない", filepath.Join(dir, "none.wav")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a, err := DecodeAudio(tt.path)
			if err == nil {
				t.Fatalf("err = nil, audio = %+v", a)
			}
		})
	}
}

func TestDecodeAudio_NoSamples(t *testing.T) {
	p := filepath.Join(t.TempDir(), "zero.wav")
	if err := os.WriteFile(p, makeWAV(44100, 1, 0, nil), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := DecodeAudio(p); !errors.Is(err, ErrEmptyAudio) {
		t.Errorf("err = %v, want ErrEmptyAudio", err)
	}
}

// clickGen は bpm の間隔でクリック音（短い減衰する 1kHz）を鳴らす。
func clickGen(rate uint32, bpm float64) func(int) int16 {
	period := int(60 / bpm * float64(rate))
	return func(i int) int16 {
		j := i % period
		if j >= 800 {
			return 0
		}
		return int16(0.9 * 32767 * math.Sin(2*math.Pi*1000*float64(j)/float64(rate)) * (1 - float64(j)/800))
	}
}

func TestDetectBPMAfterDecode(t *testing.T) {
	for _, bpm := range []float64{90, 120, 150} {
		for _, rate := range []uint32{44100, 48000} {
			t.Run(fmt.Sprintf("%vBPM_%dHz", bpm, rate), func(t *testing.T) {
				path := filepath.Join(t.TempDir(), "click.wav")
				if err := os.WriteFile(path, makeWAV(rate, 2, rate*20, clickGen(rate, bpm)), 0o600); err != nil {
					t.Fatal(err)
				}
				a, err := DecodeAudio(path)
				if err != nil {
					t.Fatal(err)
				}
				mono := a.MonoSamples()
				samples := make([]float64, len(mono))
				for i, v := range mono {
					samples[i] = float64(v)
				}
				got, _, err := beat.DetectBPM(samples, a.SampleRate)
				if err != nil {
					t.Fatal(err)
				}
				if math.Abs(got-bpm) > 1 {
					t.Errorf("BPM = %.2f, want %v ± 1", got, bpm)
				}
			})
		}
	}
}

func TestMonoSamples_ClampAndMono(t *testing.T) {
	a := &Audio{SampleRate: 44100, Channels: 1, Samples: []float32{0.5, 1.5, -2}}
	got := a.MonoSamples()
	want := []float32{0.5, 1, -1}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("[%d] = %v, want %v", i, got[i], want[i])
		}
	}
}

func TestNewPlayer(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.wav")
	if err := os.WriteFile(path, makeWAV(44100, 2, 44100, sineGen(44100, 0.5)), 0o600); err != nil {
		t.Fatal(err)
	}
	a, err := DecodeAudio(path)
	if err != nil {
		t.Fatal(err)
	}
	// ファイルを消しても、デコード済みのサンプルから再生用のオブジェクトを作れる（ファイルは開き直さない）。
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	p := a.NewPlayer()
	defer p.Close()
	if d := p.Duration(); absDur(d-time.Second) > time.Millisecond {
		t.Errorf("Duration = %v, want 1s", d)
	}
	p.Seek(300 * time.Millisecond)
	if got := p.Position(); absDur(got-300*time.Millisecond) > time.Millisecond {
		t.Errorf("Position after Seek = %v, want 300ms", got)
	}
	if p.Playing() {
		t.Error("作った直後は再生していない")
	}
}

func TestPCM(t *testing.T) {
	stereo := &Audio{SampleRate: 44100, Channels: 2, Samples: []float32{0.5, -0.5, 0.25, 0}}
	pcm := stereo.PCM(44100)
	if len(pcm) != 2*4 {
		t.Fatalf("len = %d, want 8", len(pcm))
	}
	if l := pcm16(t, pcm[0:]); l != 16384 {
		t.Errorf("L = %d, want 16384", l)
	}
	if r := pcm16(t, pcm[2:]); r != -16384 {
		t.Errorf("R = %d, want -16384", r)
	}
	mono := &Audio{SampleRate: 22050, Channels: 1, Samples: []float32{0, 0.5, 0.5, 0}}
	up := mono.PCM(44100)
	if len(up) != 8*4 {
		t.Fatalf("len = %d, want %d（2 倍に変換）", len(up), 8*4)
	}
	if l, r := binary.LittleEndian.Uint16(up[8:]), binary.LittleEndian.Uint16(up[10:]); l != r {
		t.Errorf("モノラルは左右が同じ: %d %d", l, r)
	}
	// 2 倍に補間したので、元の隣り合う 2 サンプルの中間（0 と 0.5 の間 = 0.25）が入る。
	if mid := pcm16(t, up[4:]); mid != 8192 {
		t.Errorf("補間値 = %d, want 8192", mid)
	}
}

// pcm16 は b の先頭 2 バイトを 16bit リトルエンディアンの値として読む。
func pcm16(t *testing.T, b []byte) int16 {
	t.Helper()
	var v int16
	if err := binary.Read(bytes.NewReader(b[:2]), binary.LittleEndian, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

// testdata/silence.mp3 は、MPEG-1 Layer III・44100Hz・モノラルの無音フレーム 20 個（417 バイト × 20、約 8KB）。
// 外部のファイルではなく、フレームのヘッダーと 0 のデータを並べて作った（エンコーダーは使っていない）。
// 1 フレームは 1152 サンプルなので、長さは 20 × 1152 / 44100 秒。
func TestDecodeAudio_MP3(t *testing.T) {
	a, err := DecodeAudio(filepath.Join("testdata", "silence.mp3"))
	if err != nil {
		t.Fatal(err)
	}
	if a.SampleRate != 44100 {
		t.Errorf("SampleRate = %d, want 44100", a.SampleRate)
	}
	if a.Channels < 1 || a.Channels > 2 {
		t.Errorf("Channels = %d", a.Channels)
	}
	want := time.Duration(20*1152) * time.Second / 44100
	if d := a.Duration(); absDur(d-want) > 30*time.Millisecond {
		t.Errorf("Duration = %v, want about %v", d, want)
	}
	mono := a.MonoSamples()
	if len(mono) != a.Frames() {
		t.Errorf("len(mono) = %d, want %d", len(mono), a.Frames())
	}
	for i, v := range mono {
		if v != 0 {
			t.Fatalf("無音のはずが mono[%d] = %v", i, v)
		}
	}
	// 拡張子の大文字小文字を区別しない。
	dir := t.TempDir()
	data, err := os.ReadFile(filepath.Join("testdata", "silence.mp3"))
	if err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	if err := root.WriteFile("SILENCE.MP3", data, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := DecodeAudio(filepath.Join(dir, "SILENCE.MP3")); err != nil {
		t.Errorf("大文字の拡張子: %v", err)
	}
}
