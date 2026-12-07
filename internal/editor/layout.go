package editor

import (
	"fmt"
	"time"

	"github.com/o-ga09/mad-maker/internal/beat"
	"github.com/o-ga09/mad-maker/internal/effect"
	"github.com/o-ga09/mad-maker/internal/timeline"
)

// EffectSeed はエフェクトのシード。書き出し（#10）でも同じ値を使う（D-07）。
const EffectSeed uint64 = 0x6d61646d616b6572

// SeekStep は ← / → で動かす時間。
const SeekStep = 5 * time.Second

// Rect は画面上の矩形。
type Rect struct {
	X, Y, W, H float64
}

// FitRect は imgW×imgH の画像を dstW×dstH の領域にアスペクト比を保って中央に収めた矩形を返す。
// 余白は呼び出し側が黒で塗る。寸法が正でないときはゼロの矩形を返す。
func FitRect(imgW, imgH, dstW, dstH float64) Rect {
	if imgW <= 0 || imgH <= 0 || dstW <= 0 || dstH <= 0 {
		return Rect{}
	}
	scale := dstW / imgW
	if s := dstH / imgH; s < scale {
		scale = s
	}
	w, h := imgW*scale, imgH*scale
	return Rect{X: (dstW - w) / 2, Y: (dstH - h) / 2, W: w, H: h}
}

// Transform は画像（原点が左上）を画面へ描くときの拡大率と平行移動。
type Transform struct {
	ScaleX, ScaleY float64
	TX, TY         float64
}

// ImageTransform は imgW×imgH の画像を fit の位置に置き、その中心を基準に zoom 倍して
// (shakeX, shakeY) だけずらす変換を返す。
func ImageTransform(imgW, imgH float64, fit Rect, zoom, shakeX, shakeY float64) Transform {
	if imgW <= 0 || imgH <= 0 {
		return Transform{ScaleX: 1, ScaleY: 1}
	}
	sx, sy := fit.W/imgW*zoom, fit.H/imgH*zoom
	cx, cy := fit.X+fit.W/2+shakeX, fit.Y+fit.H/2+shakeY
	return Transform{ScaleX: sx, ScaleY: sy, TX: cx - imgW*sx/2, TY: cy - imgH*sy/2}
}

// Frame はある再生位置で描くべき内容。
type Frame struct {
	ImageIndex int
	// Beat は現在の拍番号（0 始まり）。最初の拍より前は負の値。
	Beat   int
	Effect effect.State
}

// FrameAt は再生位置 pos で表示する画像とエフェクトの状態を返す。
// 曲の終わり以降は最後の画像を保つ。
func FrameAt(tl *timeline.Timeline, bpm float64, offset, duration, pos time.Duration) (Frame, error) {
	interval, err := beat.Interval(bpm)
	if err != nil {
		return Frame{}, fmt.Errorf("拍の長さの計算に失敗: %w", err)
	}
	if pos >= duration {
		pos = duration - 1
	}
	if pos < 0 {
		pos = 0
	}
	idx, _ := tl.ImageAt(pos)
	if pos < offset {
		return Frame{ImageIndex: idx, Beat: -1, Effect: effect.State{Zoom: 1}}, nil
	}
	n := int((pos - offset) / interval)
	elapsed := (pos - offset) % interval
	e := effect.Assign(EffectSeed, n)
	return Frame{ImageIndex: idx, Beat: n, Effect: e.State(EffectSeed, n, elapsed, interval)}, nil
}

// SeekTarget は pos から delta 動かした位置を [0, duration] に収めて返す。
// 曲の終わりに達したら atEnd が true になる。
func SeekTarget(pos, delta, duration time.Duration) (target time.Duration, atEnd bool) {
	target = pos + delta
	if target < 0 {
		target = 0
	}
	if target >= duration {
		return duration, true
	}
	return target, false
}

// HUDText は画面の隅に出す文字列を返す。拍番号は 1 始まりで、最初の拍の前は 0。
func HUDText(pos time.Duration, bpm float64, beatNo int) string {
	if beatNo < 0 {
		beatNo = -1
	}
	return fmt.Sprintf("%s  BPM %.1f  Beat %d", pos.Truncate(10*time.Millisecond), bpm, beatNo+1)
}
