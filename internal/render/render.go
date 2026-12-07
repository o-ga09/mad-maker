// Package render は 1 フレームの画像とエフェクトを image.RGBA に描く純 Go の描画を提供する。
// Ebitengine にも MyGo にも依存しない。書き出しが使い、配置と変換の計算は editor と共有する（ADR 0002 の B 案）。
package render

import (
	"image"
	"image/draw"
	"math"

	"github.com/o-ga09/mad-maker/internal/editor"
	"github.com/o-ga09/mad-maker/internal/effect"
)

// ToRGBA は img を *image.RGBA にして返す。すでに *image.RGBA で原点が (0,0) ならそのまま返す。
// 描画の入力にするため、読み込み時に 1 回だけ呼ぶ（描画のたびには呼ばない）。
func ToRGBA(img image.Image) *image.RGBA {
	if rgba, ok := img.(*image.RGBA); ok && rgba.Rect.Min == (image.Point{}) {
		return rgba
	}
	b := img.Bounds()
	out := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(out, out.Bounds(), img, b.Min, draw.Src)
	return out
}

// Renderer は 1 フレームを描く。作業用のバッファを持ち、描画先の大きさが変わらない限り確保しない。
// 同時に使えない（goroutine ごとに作る）。
type Renderer struct {
	cols   []col
	margin []byte // 黒で塗る 1 行分
}

// col は描画先の 1 列に対応する、元画像の隣り合う 2 列と補間の重み（0〜256）。
type col struct {
	x0, x1 int // バイト位置（4 の倍数）
	w      int32
}

// New は Renderer を返す。
func New() *Renderer { return &Renderer{} }

// Draw は dst を黒で塗り、src をアスペクト比を保って中央に収め、e のズームとシェイクを適用して描き、
// e.FlashAlpha で白を重ねる。補間は双線形（端は端の画素で延長）。
// dst と src は呼び出し側が用意して再利用する。dst は原点 (0,0)、src は ToRGBA を通したものとする。
// 画像が空のときは黒で塗るだけ。1 回の呼び出しで確保するのは、dst の幅が増えたときのバッファだけ。
func (r *Renderer) Draw(dst, src *image.RGBA, e effect.State) {
	dw, dh := dst.Rect.Dx(), dst.Rect.Dy()
	if dw <= 0 || dh <= 0 {
		return
	}
	r.fillBlack(dst, dw, dh)
	sw, sh := src.Rect.Dx(), src.Rect.Dy()
	if sw > 0 && sh > 0 {
		r.drawImage(dst, src, dw, dh, sw, sh, e)
	}
	flash(dst, dw, dh, e.FlashAlpha)
}

func (r *Renderer) fillBlack(dst *image.RGBA, dw, dh int) {
	n := dw * 4
	if cap(r.margin) < n {
		r.margin = make([]byte, n)
	}
	r.margin = r.margin[:n]
	for i := 0; i < n; i += 4 {
		r.margin[i], r.margin[i+1], r.margin[i+2], r.margin[i+3] = 0, 0, 0, 255
	}
	for y := 0; y < dh; y++ {
		copy(dst.Pix[y*dst.Stride:y*dst.Stride+n], r.margin)
	}
}

func (r *Renderer) drawImage(dst, src *image.RGBA, dw, dh, sw, sh int, e effect.State) {
	fw, fh := float64(sw), float64(sh)
	tr := editor.ImageTransform(fw, fh, editor.FitRect(fw, fh, float64(dw), float64(dh)), e.Zoom, e.ShakeX, e.ShakeY)
	if tr.ScaleX <= 0 || tr.ScaleY <= 0 {
		return
	}
	// 描画先の画素の中心が、変換後の画像の矩形に入る画素だけを描く。
	x0, x1 := span(tr.TX, fw*tr.ScaleX, dw)
	y0, y1 := span(tr.TY, fh*tr.ScaleY, dh)
	if x0 >= x1 || y0 >= y1 {
		return
	}
	if cap(r.cols) < dw {
		r.cols = make([]col, dw)
	}
	cols := r.cols[:dw]
	for x := x0; x < x1; x++ {
		a, b, w := sample(float64(x)+0.5, tr.TX, tr.ScaleX, sw)
		cols[x] = col{x0: a * 4, x1: b * 4, w: w}
	}
	for y := y0; y < y1; y++ {
		ya, yb, wy := sample(float64(y)+0.5, tr.TY, tr.ScaleY, sh)
		row0 := src.Pix[ya*src.Stride:]
		row1 := src.Pix[yb*src.Stride:]
		out := dst.Pix[y*dst.Stride:]
		for x := x0; x < x1; x++ {
			c := cols[x]
			o := out[x*4 : x*4+4 : x*4+4]
			for k := 0; k < 3; k++ {
				top := int32(row0[c.x0+k])*(256-c.w) + int32(row0[c.x1+k])*c.w
				bot := int32(row1[c.x0+k])*(256-c.w) + int32(row1[c.x1+k])*c.w
				o[k] = clampByte((top*(256-wy) + bot*wy + 1<<15) >> 16)
			}
		}
	}
}

// span は [origin, origin+length) に中心が入る画素の範囲 [from, to) を [0, limit) に収めて返す。
func span(origin, length float64, limit int) (from, to int) {
	from = int(math.Ceil(origin - 0.5))
	to = int(math.Ceil(origin + length - 0.5))
	return max(from, 0), min(to, limit)
}

// sample は描画先の座標 p（画素の中心）に対応する元画像の隣り合う 2 つの添字と、後者の重み（0〜256）を返す。
func sample(p, origin, scale float64, n int) (i0, i1 int, w int32) {
	u := (p-origin)/scale - 0.5
	f := math.Floor(u)
	w = int32((u - f) * 256)
	i0, i1 = int(f), int(f)+1
	if i0 < 0 {
		i0, w = 0, 0
	}
	if i1 > n-1 {
		i1 = n - 1
		if i0 > i1 {
			i0 = i1
		}
	}
	return i0, i1, w
}

// flash は dst 全体に不透明度 alpha（0〜1）の白を重ねる。
func flash(dst *image.RGBA, dw, dh int, alpha float64) {
	a := int32(math.Round(math.Min(math.Max(alpha, 0), 1) * 256))
	if a == 0 {
		return
	}
	var lut [256]uint8
	for c := range lut {
		lut[c] = clampByte((int32(c)*(256-a) + 255*a + 128) >> 8)
	}
	for y := 0; y < dh; y++ {
		row := dst.Pix[y*dst.Stride : y*dst.Stride+dw*4]
		for i := 0; i < len(row); i += 4 {
			row[i], row[i+1], row[i+2] = lut[row[i]], lut[row[i+1]], lut[row[i+2]]
		}
	}
}

// clampByte は v を 0〜255 に収めて uint8 にする。補間と合成の結果は範囲内だが、変換の安全をここで保証する。
func clampByte(v int32) uint8 {
	return uint8(min(max(v, 0), 255))
}
