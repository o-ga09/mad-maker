package editor

import (
	"fmt"
	"time"

	"github.com/o-ga09/mad-maker/internal/effect"
	"github.com/o-ga09/mad-maker/internal/timeline"
)

// タイムラインの表示範囲（D-13）：再生位置を含む 8 小節（1 小節 = 4 拍）。再生に合わせてページごとに送る。
const (
	BarsPerView  = 8
	BeatsPerView = BarsPerView * effect.BeatsPerBar
)

// View はタイムラインに表示する範囲。最初の拍（オフセット）を拍 0 として、StartBeat から BeatsPerView 拍分。
// 画面の描画に依存しない純粋な計算で、表示範囲・クリップの位置・シーク先を求める。
type View struct {
	// StartBeat は窓の先頭の拍番号（0 始まり。BeatsPerView の倍数）。
	StartBeat int
	Interval  time.Duration // 1 拍の長さ
	Offset    time.Duration // 最初の拍の位置
}

// NewView は再生位置 pos を含む表示範囲を返す。pos がオフセットより前のときは、最初のページ。
func NewView(pos, offset, interval time.Duration) View {
	page := 0
	if interval > 0 && pos >= offset {
		page = int((pos - offset) / interval / BeatsPerView)
	}
	return View{StartBeat: page * BeatsPerView, Interval: interval, Offset: offset}
}

// Start は窓の先頭の時刻。End は末尾（含まない）。
func (v View) Start() time.Duration { return v.Offset + time.Duration(v.StartBeat)*v.Interval }

// End は窓の末尾の時刻。
func (v View) End() time.Duration { return v.Start() + v.Span() }

// Span は窓の長さ。
func (v View) Span() time.Duration { return BeatsPerView * v.Interval }

// FirstBar は窓の先頭の小節番号（1 始まり）。
func (v View) FirstBar() int { return v.StartBeat/effect.BeatsPerBar + 1 }

// RangeText は表示範囲の文字列：「小節 41–48 · 拍 160–191」（拍は 0 始まり）。
func (v View) RangeText() string {
	return fmt.Sprintf("小節 %d–%d · 拍 %d–%d", v.FirstBar(), v.FirstBar()+BarsPerView-1, v.StartBeat, v.StartBeat+BeatsPerView-1)
}

// XOf は時刻 t の窓の中での位置（先頭 0、末尾 1。窓の外では 0 未満・1 超）。
func (v View) XOf(t time.Duration) float64 {
	if v.Span() <= 0 {
		return 0
	}
	return float64(t-v.Start()) / float64(v.Span())
}

// ClampedX は XOf を 0〜1 に収める。再生ヘッドを窓の端に留めるのに使う。
func (v View) ClampedX(t time.Duration) float64 { return min(max(v.XOf(t), 0), 1) }

// SeekTarget は窓の中の位置 x（0〜1。はみ出してもよい）に対応する時刻を、0〜duration に収めて返す（D-10、D-04）。
func (v View) SeekTarget(x float64, duration time.Duration) time.Duration {
	t := v.Start() + time.Duration(x*float64(v.Span()))
	return min(max(t, 0), duration)
}

// BeatX は窓の i 番目の拍（0〜BeatsPerView）の位置。
func (v View) BeatX(i int) float64 { return float64(i) / BeatsPerView }

// BeatNumber は窓の i 番目の拍の拍番号（0 始まり）。
func (v View) BeatNumber(i int) int { return v.StartBeat + i }

// BarNumber は窓の i 番目の拍が属する小節の番号（1 始まり）。
func (v View) BarNumber(i int) int { return (v.StartBeat+i)/effect.BeatsPerBar + 1 }

// IsBarHead は窓の i 番目の拍が小節の頭か。
func (v View) IsBarHead(i int) bool { return (v.StartBeat+i)%effect.BeatsPerBar == 0 }

// Clip は画像トラックの 1 つのクリップ。X0・X1 は窓の中の位置（0〜1）。
type Clip struct {
	ImageIndex int
	Beat       int // 区間の頭の拍番号
	X0, X1     float64
}

// Clips は segs のうち窓にかかる区間を、窓の中の位置にしたクリップとして dst に追加して返す。
// dst の容量が足りれば確保しない。最後の区間が拍の途中で終わるときは、その位置で終わる。
func (v View) Clips(segs []timeline.Segment, dst []Clip) []Clip {
	dst = dst[:0]
	start, end := v.Start(), v.End()
	for _, sg := range segs {
		if sg.End <= start || sg.Start >= end {
			continue
		}
		dst = append(dst, Clip{
			ImageIndex: sg.ImageIndex, Beat: sg.Beat,
			X0: v.ClampedX(sg.Start), X1: v.ClampedX(sg.End),
		})
	}
	return dst
}

// Peaks は波形の表示用に、音のサンプル（インターリーブ。channels チャンネル）を 1 秒あたり perSecond 個の
// バケットにまとめ、各バケットの最大の絶対値（0〜1）を返す。読み込み時に 1 回だけ計算し、毎フレームは計算しない（NFR-03）。
func Peaks(samples []float32, channels, sampleRate, perSecond int) []float32 {
	if channels < 1 || sampleRate < 1 || perSecond < 1 || len(samples) < channels {
		return nil
	}
	frames := len(samples) / channels
	// バケットはフレーム番号から時刻で決める（b = frame × perSecond / sampleRate）。sampleRate が perSecond で割り切れなくても、
	// PeakRange が前提とする「ちょうど 1 秒あたり perSecond 個」の時間軸とずれない。
	out := make([]float32, (int64(frames)*int64(perSecond)+int64(sampleRate)-1)/int64(sampleRate))
	for i := 0; i < frames*channels; i++ {
		v := samples[i]
		if v < 0 {
			v = -v
		}
		if v > 1 {
			v = 1
		}
		b := int(int64(i/channels) * int64(perSecond) / int64(sampleRate))
		if v > out[b] {
			out[b] = v
		}
	}
	return out
}

// PeakRange は時刻 a〜b（b を含まない）にかかるバケットの最大値を返す。peaks は 1 秒あたり perSecond 個。
// 範囲が曲の外なら 0。描画では、1 画素に対応する時間の範囲で呼ぶ。
func PeakRange(peaks []float32, perSecond int, a, b time.Duration) float32 {
	if perSecond < 1 || b <= a || len(peaks) == 0 {
		return 0
	}
	// 整数で計算する（浮動小数点の丸めで、境目がちょうど 1 つずれないように）。
	ps, sec := int64(perSecond), int64(time.Second)
	i0 := int(max(int64(a)*ps/sec, 0))
	i1 := int(min((int64(b)*ps+sec-1)/sec, int64(len(peaks))))
	var m float32
	for i := i0; i < i1; i++ {
		m = max(m, peaks[i])
	}
	return m
}
