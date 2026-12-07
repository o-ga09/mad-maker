package editor

import (
	"math"
	"testing"
	"time"

	"github.com/o-ga09/mad-maker/internal/timeline"
)

func TestFitRect(t *testing.T) {
	tests := []struct {
		name           string
		iw, ih, dw, dh float64
		want           Rect
	}{
		{"同じ比率", 1280, 720, 1280, 720, Rect{0, 0, 1280, 720}},
		{"縦長は左右に余白", 100, 200, 400, 400, Rect{100, 0, 200, 400}},
		{"横長は上下に余白", 200, 100, 400, 400, Rect{0, 100, 400, 200}},
		{"小さい画像は拡大", 10, 10, 100, 50, Rect{25, 0, 50, 50}},
		{"画像サイズ 0", 0, 10, 100, 50, Rect{}},
		{"ウィンドウサイズ 0", 10, 10, 0, 50, Rect{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := FitRect(tt.iw, tt.ih, tt.dw, tt.dh); got != tt.want {
				t.Errorf("FitRect = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestImageTransform(t *testing.T) {
	fit := Rect{X: 100, Y: 0, W: 200, H: 400}
	tests := []struct {
		name         string
		zoom, sx, sy float64
		want         Transform
	}{
		{"等倍", 1, 0, 0, Transform{2, 2, 100, 0}},
		{"ズームは中心基準", 2, 0, 0, Transform{4, 4, 0, -200}},
		{"シェイクは平行移動", 1, 5, -3, Transform{2, 2, 105, -3}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ImageTransform(100, 200, fit, tt.zoom, tt.sx, tt.sy)
			if got != tt.want {
				t.Errorf("ImageTransform = %+v, want %+v", got, tt.want)
			}
		})
	}
	if got := ImageTransform(0, 0, fit, 1, 0, 0); got != (Transform{ScaleX: 1, ScaleY: 1}) {
		t.Errorf("画像サイズ 0 は恒等変換のはず: %+v", got)
	}
}

func TestFrameAt(t *testing.T) {
	const bpm = 120 // 1 拍 500ms
	dur := 10 * time.Second
	offset := time.Second
	tl, err := timeline.New(timeline.Params{BPM: bpm, Offset: offset, Duration: dur, ImageCount: 3, BeatsPerSwitch: 1})
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name      string
		pos       time.Duration
		wantImage int
		wantBeat  int
	}{
		{"最初の拍の前", 500 * time.Millisecond, 0, -1},
		{"最初の拍の頭", time.Second, 0, 0},
		{"2 拍目", 1600 * time.Millisecond, 1, 1},
		{"4 拍目の直前", 2499 * time.Millisecond, 2, 2},
		{"3 枚を一周", 2500 * time.Millisecond, 0, 3},
		{"曲の終わりでは最後の拍", dur, 2, 17},
		{"負の位置は 0 扱い", -time.Second, 0, -1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f, err := FrameAt(tl, bpm, offset, dur, tt.pos)
			if err != nil {
				t.Fatal(err)
			}
			if f.Beat != tt.wantBeat {
				t.Errorf("Beat = %d, want %d", f.Beat, tt.wantBeat)
			}
			if tt.wantBeat >= 0 && f.ImageIndex != tt.wantImage {
				t.Errorf("ImageIndex = %d, want %d", f.ImageIndex, tt.wantImage)
			}
			if f.Effect.Zoom < 1 || math.IsNaN(f.Effect.FlashAlpha) {
				t.Errorf("不正なエフェクト状態: %+v", f.Effect)
			}
		})
	}
	if _, err := FrameAt(tl, 0, offset, dur, 0); err == nil {
		t.Error("BPM 0 はエラーのはず")
	}
}

func TestFrameAtSameInputSameResult(t *testing.T) {
	tl, _ := timeline.New(timeline.Params{BPM: 100, Duration: time.Minute, ImageCount: 2, BeatsPerSwitch: 1})
	a, _ := FrameAt(tl, 100, 0, time.Minute, 7*time.Second)
	b, _ := FrameAt(tl, 100, 0, time.Minute, 7*time.Second)
	if a != b {
		t.Errorf("同じ入力で結果が違う: %+v vs %+v", a, b)
	}
}

func TestSeekTarget(t *testing.T) {
	dur := 60 * time.Second
	tests := []struct {
		name       string
		pos, delta time.Duration
		want       time.Duration
		wantEnd    bool
	}{
		{"進む", 10 * time.Second, SeekStep, 15 * time.Second, false},
		{"戻る", 10 * time.Second, -SeekStep, 5 * time.Second, false},
		{"先頭で止まる", 2 * time.Second, -SeekStep, 0, false},
		{"終わりを超えると終わりで停止", 58 * time.Second, SeekStep, dur, true},
		{"ちょうど終わり", 55 * time.Second, SeekStep, dur, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, end := SeekTarget(tt.pos, tt.delta, dur)
			if got != tt.want || end != tt.wantEnd {
				t.Errorf("SeekTarget = %v, %v; want %v, %v", got, end, tt.want, tt.wantEnd)
			}
		})
	}
}

func TestHUDText(t *testing.T) {
	tests := []struct {
		pos  time.Duration
		beat int
		want string
	}{
		{1234 * time.Millisecond, 3, "1.23s  BPM 120.0  Beat 4"},
		{0, -1, "0s  BPM 120.0  Beat 0"},
	}
	for _, tt := range tests {
		if got := HUDText(tt.pos, 120, tt.beat); got != tt.want {
			t.Errorf("HUDText = %q, want %q", got, tt.want)
		}
	}
}
