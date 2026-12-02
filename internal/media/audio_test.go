package media

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"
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
		dstRate  int
		channels uint16
		seconds  float64
	}{
		{"44100 mono のまま", 44100, 44100, 1, 0.5},
		{"48000 stereo のまま", 48000, 48000, 2, 0.25},
		{"22050 を 44100 に変換", 22050, 44100, 1, 0.5},
		{"44100 を 48000 に変換", 44100, 48000, 2, 0.5},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			frames := uint32(float64(tt.srcRate) * tt.seconds)
			wavData := makeWAV(tt.srcRate, tt.channels, frames, sineGen(tt.srcRate, 0.5))
			path := filepath.Join(t.TempDir(), "a.WAV")
			if err := os.WriteFile(path, wavData, 0o600); err != nil {
				t.Fatal(err)
			}
			a, err := DecodeAudio(path, tt.dstRate)
			if err != nil {
				t.Fatal(err)
			}
			if a.SampleRate != tt.dstRate {
				t.Errorf("SampleRate = %d, want %d", a.SampleRate, tt.dstRate)
			}
			want := time.Duration(tt.seconds * float64(time.Second))
			if d := a.Duration(); absDur(d-want) > 5*time.Millisecond {
				t.Errorf("Duration = %v, want about %v", d, want)
			}
			mono := a.MonoSamples()
			if len(mono) != len(a.PCM)/4 {
				t.Errorf("len(mono) = %d, want %d", len(mono), len(a.PCM)/4)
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
	a := &Audio{SampleRate: 44100, PCM: []byte{
		0x00, 0x40, 0x00, 0xC0, // L=16384, R=-16384
		0x00, 0x40, 0x00, 0x00, // L=16384, R=0
	}}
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
		rate int
	}{
		{"未対応の拡張子", write("a.ogg", good), 44100},
		{"拡張子なし", write("noext", good), 44100},
		{"壊れた wav", write("bad.wav", []byte("not a wav file at all")), 44100},
		{"空の wav", write("empty.wav", nil), 44100},
		{"壊れた mp3", write("bad.mp3", []byte("not an mp3 file at all")), 44100},
		{"存在しない", filepath.Join(dir, "none.wav"), 44100},
		{"未対応のレート", write("ok.wav", good), 22050},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a, err := DecodeAudio(tt.path, tt.rate)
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
	if _, err := DecodeAudio(p, 44100); !errors.Is(err, ErrEmptyAudio) {
		t.Errorf("err = %v, want ErrEmptyAudio", err)
	}
}
