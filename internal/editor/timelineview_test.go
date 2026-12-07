package editor

import (
	"math"
	"testing"
	"time"

	"github.com/o-ga09/mad-maker/internal/timeline"
)

const beat120 = 500 * time.Millisecond // 120 BPM

func TestNewView(t *testing.T) {
	tests := []struct {
		name         string
		pos, offset  time.Duration
		wantStart    int
		wantFirstBar int
	}{
		{"曲の先頭", 0, 0, 0, 1},
		{"最初のページの最後の拍（拍 31）", 15*time.Second + 999*time.Millisecond, 0, 0, 1},
		{"次のページの先頭（拍 32）", 16 * time.Second, 0, 32, 9},
		{"3 ページ目の途中", 40 * time.Second, 0, 64, 17},
		{"オフセットを基準にする", 16*time.Second + 100*time.Millisecond, 100 * time.Millisecond, 32, 9},
		{"オフセットの直前は最初のページ", 100 * time.Millisecond, 300 * time.Millisecond, 0, 1},
		{"負の位置は最初のページ", -time.Second, 0, 0, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := NewView(tt.pos, tt.offset, beat120)
			if v.StartBeat != tt.wantStart || v.FirstBar() != tt.wantFirstBar {
				t.Errorf("StartBeat=%d FirstBar=%d, want %d, %d", v.StartBeat, v.FirstBar(), tt.wantStart, tt.wantFirstBar)
			}
		})
	}
}

func TestViewRangeText(t *testing.T) {
	tests := []struct {
		pos  time.Duration
		want string
	}{
		{0, "小節 1–8 · 拍 0–31"},
		{16 * time.Second, "小節 9–16 · 拍 32–63"},
		{320 * time.Second, "小節 161–168 · 拍 640–671"},
	}
	for _, tt := range tests {
		if got := NewView(tt.pos, 0, beat120).RangeText(); got != tt.want {
			t.Errorf("pos=%v: %q, want %q", tt.pos, got, tt.want)
		}
	}
	// デザインの例：小節 41–48 · 拍 160–191（拍は 0 始まり）
	if got := NewView(80*time.Second, 0, beat120).RangeText(); got != "小節 41–48 · 拍 160–191" {
		t.Errorf("デザインの例: %q", got)
	}
}

func TestViewXAndTimeAt(t *testing.T) {
	v := NewView(0, 200*time.Millisecond, beat120) // 窓は 0.2s 〜 16.2s
	tests := []struct {
		name string
		t    time.Duration
		want float64
	}{
		{"窓の先頭", 200 * time.Millisecond, 0},
		{"窓の末尾", 16*time.Second + 200*time.Millisecond, 1},
		{"中央", 8*time.Second + 200*time.Millisecond, 0.5},
		{"窓の前（オフセットより前）", 0, -0.2 / 16},
	}
	for _, tt := range tests {
		if got := v.XOf(tt.t); math.Abs(got-tt.want) > 1e-9 {
			t.Errorf("%s: XOf = %v, want %v", tt.name, got, tt.want)
		}
	}
	if got := v.ClampedX(0); got != 0 {
		t.Errorf("再生ヘッドは窓の外でも端に留める: %v", got)
	}
	if got := v.ClampedX(time.Hour); got != 1 {
		t.Errorf("窓の後ろも端: %v", got)
	}
}

func TestViewSeekTarget(t *testing.T) {
	const dur = 10 * time.Second
	v := NewView(0, 0, beat120) // 窓は 0 〜 16s。曲は 10s で、窓の途中で終わる
	tests := []struct {
		name string
		x    float64
		want time.Duration
	}{
		{"先頭", 0, 0},
		{"中央", 0.25, 4 * time.Second},
		{"曲の終わり", 10.0 / 16, dur},
		{"曲の終わりより右は曲の長さに収める", 0.9, dur},
		{"左にはみ出したら 0", -0.3, 0},
		{"右にはみ出したら曲の長さ", 1.4, dur},
	}
	for _, tt := range tests {
		if got := v.SeekTarget(tt.x, dur); got != tt.want {
			t.Errorf("%s: SeekTarget(%v) = %v, want %v", tt.name, tt.x, got, tt.want)
		}
	}
	// 2 ページ目（16s〜）
	v2 := NewView(20*time.Second, 0, beat120)
	if got := v2.SeekTarget(0.5, 30*time.Second); got != 24*time.Second {
		t.Errorf("2 ページ目の中央 = %v, want 24s", got)
	}
}

func TestViewClips(t *testing.T) {
	mk := func(dur time.Duration, offset time.Duration, per int) []timeline.Segment {
		tl, err := timeline.New(timeline.Params{BPM: 120, Offset: offset, Duration: dur, ImageCount: 3, BeatsPerSwitch: per})
		if err != nil {
			t.Fatal(err)
		}
		return tl.Segments()
	}
	t.Run("1 拍ごと：窓の中を埋める", func(t *testing.T) {
		v := NewView(0, 0, beat120)
		clips := v.Clips(mk(20*time.Second, 0, 1), nil)
		if len(clips) != 32 {
			t.Fatalf("clips = %d, want 32", len(clips))
		}
		if clips[0].X0 != 0 || math.Abs(clips[0].X1-1.0/32) > 1e-9 || clips[0].ImageIndex != 0 || clips[1].ImageIndex != 1 || clips[3].ImageIndex != 0 {
			t.Errorf("先頭のクリップ: %+v %+v %+v", clips[0], clips[1], clips[3])
		}
		if math.Abs(clips[31].X1-1) > 1e-9 {
			t.Errorf("最後のクリップは窓の右端まで: %+v", clips[31])
		}
	})
	t.Run("4 拍ごと：間隔を変えると区間が変わる", func(t *testing.T) {
		v := NewView(0, 0, beat120)
		clips := v.Clips(mk(20*time.Second, 0, 4), nil)
		if len(clips) != 8 || math.Abs(clips[0].X1-0.125) > 1e-9 {
			t.Errorf("8 クリップ・1 つが窓の 1/8: %d %+v", len(clips), clips[0])
		}
	})
	t.Run("最後の区間が拍の途中で終わる", func(t *testing.T) {
		v := NewView(0, 0, beat120)
		clips := v.Clips(mk(10*time.Second+200*time.Millisecond, 0, 1), nil)
		last := clips[len(clips)-1]
		if math.Abs(last.X1-10.2/16) > 1e-9 {
			t.Errorf("曲の長さで終わる: X1 = %v, want %v", last.X1, 10.2/16)
		}
	})
	t.Run("2 ページ目は窓にかかる区間だけ", func(t *testing.T) {
		v := NewView(17*time.Second, 0, beat120)
		clips := v.Clips(mk(20*time.Second, 0, 1), nil)
		if len(clips) != 8 || clips[0].X0 != 0 {
			t.Errorf("16〜20s の 8 拍: %d %+v", len(clips), clips[0])
		}
	})
	t.Run("オフセットがあると最初のクリップは窓の途中から始まらない", func(t *testing.T) {
		v := NewView(0, 300*time.Millisecond, beat120)
		clips := v.Clips(mk(20*time.Second, 300*time.Millisecond, 1), nil)
		if len(clips) == 0 || clips[0].X0 < 0 || clips[0].X0 > 0.001 {
			t.Errorf("clips[0] = %+v", clips[0])
		}
	})
	t.Run("窓の外の区間は含めない・バッファを再利用する", func(t *testing.T) {
		v := NewView(100*time.Second, 0, beat120)
		buf := make([]Clip, 0, 64)
		clips := v.Clips(mk(20*time.Second, 0, 1), buf)
		if len(clips) != 0 {
			t.Errorf("曲の外の窓にクリップはない: %d", len(clips))
		}
		v0 := NewView(0, 0, beat120)
		got := v0.Clips(mk(20*time.Second, 0, 1), buf)
		if &got[0] != &buf[:1][0] {
			t.Error("dst の容量が足りれば確保しない")
		}
	})
}

func TestBeatX(t *testing.T) {
	v := NewView(0, 0, beat120)
	if v.BeatX(0) != 0 || v.BeatX(16) != 0.5 || v.BeatX(32) != 1 {
		t.Errorf("BeatX: %v %v %v", v.BeatX(0), v.BeatX(16), v.BeatX(32))
	}
	if got := v.BeatNumber(5); got != 5 {
		t.Errorf("BeatNumber = %d", got)
	}
	v2 := NewView(16*time.Second, 0, beat120)
	if v2.BeatNumber(5) != 37 || !v2.IsBarHead(0) || v2.IsBarHead(1) || !v2.IsBarHead(4) || v2.BarNumber(4) != 10 {
		t.Errorf("2 ページ目: beat=%d head0=%v head1=%v bar=%d", v2.BeatNumber(5), v2.IsBarHead(0), v2.IsBarHead(1), v2.BarNumber(4))
	}
}

func TestPeaks(t *testing.T) {
	// 10 サンプル/秒のバケット（レート 100 → 10 サンプルごと）。
	mono := make([]float32, 100)
	mono[15] = 0.5
	mono[95] = -0.8
	got := Peaks(mono, 1, 100, 10)
	if len(got) != 10 || got[1] != 0.5 || got[9] != 0.8 || got[0] != 0 {
		t.Errorf("mono: %v", got)
	}
	stereo := []float32{0.1, -0.9, 0.2, 0.3} // 2 フレーム
	if got := Peaks(stereo, 2, 2, 1); len(got) != 1 || got[0] != 0.9 {
		t.Errorf("stereo は左右の大きい方: %v", got)
	}
	if got := Peaks(nil, 1, 100, 10); len(got) != 0 {
		t.Errorf("空: %v", got)
	}
	if got := Peaks([]float32{2, 0}, 1, 2, 1); got[0] != 1 {
		t.Errorf("1 を超える値は 1 に収める: %v", got)
	}
	if got := Peaks(mono, 1, 100, 0); got != nil {
		t.Errorf("perSecond が 0 以下なら nil: %v", got)
	}
}

func TestPeakRange(t *testing.T) {
	peaks := []float32{0.1, 0.2, 0.9, 0.3, 0.4} // 10 個/秒：0.1 秒ごと
	tests := []struct {
		name string
		a, b time.Duration
		want float32
	}{
		{"1 つのバケット", 200 * time.Millisecond, 300 * time.Millisecond, 0.9},
		{"全体", 0, time.Second, 0.9},
		{"範囲の外は 0", 5 * time.Second, 6 * time.Second, 0},
		{"負の範囲は 0 から", -time.Second, 100 * time.Millisecond, 0.1},
		{"終わりをはみ出す", 400 * time.Millisecond, 10 * time.Second, 0.4},
		{"逆順は 0", time.Second, 0, 0},
	}
	for _, tt := range tests {
		if got := PeakRange(peaks, 10, tt.a, tt.b); got != tt.want {
			t.Errorf("%s: %v, want %v", tt.name, got, tt.want)
		}
	}
}

// 100 で割り切れないサンプルレートでも、バケットの時間軸は PeakRange の前提（ちょうど 1 秒あたり perSecond 個）と一致する。
func TestPeaksTimeAxisNonDivisibleRate(t *testing.T) {
	const perSecond = 100
	for _, rate := range []int{22050, 11025, 44100, 48000, 32000} {
		for _, at := range []time.Duration{0, 1230 * time.Millisecond, 59*time.Second + 999*time.Millisecond, 4*time.Minute + 59*time.Second} {
			frames := rate * 300 // 5 分
			samples := make([]float32, frames)
			frame := int(int64(at) * int64(rate) / int64(time.Second))
			samples[frame] = 0.7 // この時刻にだけパルスがある
			peaks := Peaks(samples, 1, rate, perSecond)
			if want := (int64(frames)*perSecond + int64(rate) - 1) / int64(rate); int64(len(peaks)) != want {
				t.Fatalf("%dHz: len = %d, want %d", rate, len(peaks), want)
			}
			// パルスの時刻を含む 10ms の範囲で見つかり、その前後の範囲（隣のバケットの外）では見つからない。
			bucket := time.Second / perSecond
			at = time.Duration(int64(frame) * int64(time.Second) / int64(rate)) // パルスのフレームの時刻
			start := at.Truncate(bucket)
			if got := PeakRange(peaks, perSecond, start, start+bucket); got != 0.7 {
				t.Errorf("%dHz %v: パルスの範囲で %v（0.7 のはず。時間軸がずれている）", rate, at, got)
			}
			if got := PeakRange(peaks, perSecond, start+bucket, start+2*bucket); got != 0 {
				t.Errorf("%dHz %v: 次の範囲に漏れている: %v", rate, at, got)
			}
			if start >= bucket {
				if got := PeakRange(peaks, perSecond, start-bucket, start); got != 0 {
					t.Errorf("%dHz %v: 前の範囲に漏れている: %v", rate, at, got)
				}
			}
		}
	}
}
