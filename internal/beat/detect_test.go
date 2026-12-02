package beat

import (
	"errors"
	"math"
	"testing"
)

const testRate = 44100

// clickTrack は bpm の間隔で、offset 秒から減衰するクリック音を並べた
// seconds 秒のモノラル音声を生成する。
func clickTrack(bpm, offset, seconds float64) []float64 {
	samples := make([]float64, int(seconds*testRate))
	interval := 60 / bpm
	for t := offset; t < seconds; t += interval {
		start := int(t * testRate)
		for i := 0; i < 1500 && start+i < len(samples); i++ {
			env := math.Exp(-float64(i) / 200)
			samples[start+i] += env * math.Sin(2*math.Pi*1000*float64(i)/testRate)
		}
	}
	return samples
}

func TestDetectBPM(t *testing.T) {
	tests := []struct {
		name   string
		bpm    float64
		offset float64
	}{
		{name: "90 BPM", bpm: 90, offset: 0},
		{name: "120 BPM", bpm: 120, offset: 0},
		{name: "150 BPM", bpm: 150, offset: 0},
		{name: "120 BPM with offset", bpm: 120, offset: 0.3},
		{name: "90 BPM with offset", bpm: 90, offset: 0.25},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			samples := clickTrack(tt.bpm, tt.offset, 20)
			gotBPM, gotOffset, err := DetectBPM(samples, testRate)
			if err != nil {
				t.Fatalf("DetectBPM() error = %v", err)
			}
			if math.Abs(gotBPM-tt.bpm) > 1 {
				t.Errorf("bpm = %v, want %v ±1", gotBPM, tt.bpm)
			}
			if math.Abs(gotOffset-tt.offset) > 0.03 {
				t.Errorf("offset = %v, want %v ±0.03", gotOffset, tt.offset)
			}
			if length := float64(len(samples)) / testRate; gotOffset < 0 || gotOffset >= length {
				t.Errorf("offset = %v, want in [0, %v)", gotOffset, length)
			}
		})
	}
}

func TestDetectBPMErrors(t *testing.T) {
	tests := []struct {
		name       string
		samples    []float64
		sampleRate int
		wantNoBeat bool
	}{
		{name: "silence", samples: make([]float64, testRate*10), sampleRate: testRate, wantNoBeat: true},
		{name: "empty", samples: nil, sampleRate: testRate, wantNoBeat: true},
		{name: "too short", samples: clickTrack(120, 0, 1), sampleRate: testRate, wantNoBeat: true},
		{name: "zero sample rate", samples: clickTrack(120, 0, 5), sampleRate: 0},
		{name: "negative sample rate", samples: clickTrack(120, 0, 5), sampleRate: -1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, err := DetectBPM(tt.samples, tt.sampleRate)
			if err == nil {
				t.Fatal("DetectBPM() error = nil, want error")
			}
			if got := errors.Is(err, ErrNoBeat); got != tt.wantNoBeat {
				t.Errorf("errors.Is(err, ErrNoBeat) = %v, want %v (err = %v)", got, tt.wantNoBeat, err)
			}
		})
	}
}

func BenchmarkDetectBPM3Min(b *testing.B) {
	samples := clickTrack(128, 0.1, 180)
	b.ResetTimer()
	for b.Loop() {
		if _, _, err := DetectBPM(samples, testRate); err != nil {
			b.Fatal(err)
		}
	}
}
