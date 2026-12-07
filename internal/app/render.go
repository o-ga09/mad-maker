package app

import (
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/o-ga09/mad-maker/internal/editor"
	"github.com/o-ga09/mad-maker/internal/effect"
)

// renderer はプレビュー用に 1 フレームの画像とエフェクトを描く。書き出しは純 Go の render を使い、配置と変換の計算（editor）を共有する。
type renderer struct {
	white   *ebiten.Image
	op      ebiten.DrawImageOptions
	flashOp ebiten.DrawImageOptions
}

func newRenderer() *renderer {
	white := ebiten.NewImage(1, 1)
	white.Fill(color.White)
	return &renderer{white: white}
}

// draw は dst を黒で塗り、img を余白つきで収めてエフェクトを適用して描く。毎フレーム呼ばれるので確保しない。
func (r *renderer) draw(dst, img *ebiten.Image, e effect.State) {
	dst.Fill(color.Black)
	db, ib := dst.Bounds(), img.Bounds()
	dw, dh := float64(db.Dx()), float64(db.Dy())
	iw, ih := float64(ib.Dx()), float64(ib.Dy())
	tr := editor.ImageTransform(iw, ih, editor.FitRect(iw, ih, dw, dh), e.Zoom, e.ShakeX, e.ShakeY)
	r.op.GeoM.Reset()
	r.op.GeoM.Scale(tr.ScaleX, tr.ScaleY)
	r.op.GeoM.Translate(tr.TX, tr.TY)
	r.op.Filter = ebiten.FilterLinear
	dst.DrawImage(img, &r.op)

	if a := e.FlashAlpha; a > 0 {
		r.flashOp.GeoM.Reset()
		r.flashOp.GeoM.Scale(dw, dh)
		r.flashOp.ColorScale.Reset()
		r.flashOp.ColorScale.ScaleAlpha(float32(a))
		dst.DrawImage(r.white, &r.flashOp)
	}
}

// dim は dst 全体を暗くする。ダイアログの背景用。
func (r *renderer) dim(dst *ebiten.Image, alpha float32) {
	b := dst.Bounds()
	r.flashOp.GeoM.Reset()
	r.flashOp.GeoM.Scale(float64(b.Dx()), float64(b.Dy()))
	r.flashOp.ColorScale.Reset()
	r.flashOp.ColorScale.Scale(0, 0, 0, alpha)
	dst.DrawImage(r.white, &r.flashOp)
}
