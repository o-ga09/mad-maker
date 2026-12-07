package render

import (
	"image"
	"image/color"
	"testing"

	"github.com/o-ga09/mad-maker/internal/effect"
)

func solid(w, h int, c color.RGBA) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = c.R, c.G, c.B, c.A
	}
	return img
}

var (
	red   = color.RGBA{200, 40, 40, 255}
	black = color.RGBA{0, 0, 0, 255}
	white = color.RGBA{255, 255, 255, 255}
)

func TestDraw(t *testing.T) {
	const dw, dh = 160, 90
	rest := effect.State{Zoom: 1}
	tests := []struct {
		name     string
		src      *image.RGBA
		e        effect.State
		wantAt   map[image.Point]color.RGBA
		wantTone func(t *testing.T, dst *image.RGBA)
	}{
		{
			name: "横長（16:9）は全面に広がる",
			src:  solid(32, 18, red), e: rest,
			wantAt: map[image.Point]color.RGBA{{0, 0}: red, {80, 45}: red, {159, 89}: red},
		},
		{
			name: "縦長は左右が黒の余白",
			src:  solid(9, 16, red), e: rest,
			wantAt: map[image.Point]color.RGBA{{2, 45}: black, {157, 45}: black, {80, 45}: red, {80, 0}: red, {80, 89}: red},
		},
		{
			name: "正方形は左右が黒の余白",
			src:  solid(10, 10, red), e: rest,
			wantAt: map[image.Point]color.RGBA{{10, 45}: black, {149, 45}: black, {80, 45}: red},
		},
		{
			name: "横に長い画像は上下が黒の余白",
			src:  solid(40, 10, red), e: rest,
			wantAt: map[image.Point]color.RGBA{{80, 2}: black, {80, 87}: black, {80, 45}: red, {0, 45}: red},
		},
		{
			name: "ズーム最大でも中心の色は同じで余白が縮む",
			src:  solid(9, 16, red), e: effect.State{Zoom: 1 + effect.MaxZoomGain},
			wantAt: map[image.Point]color.RGBA{{80, 45}: red, {2, 45}: black, {54, 45}: red, {80, 0}: red},
		},
		{
			name: "シェイクで右へ 12px ずれる（縦長の左の余白が広がる）",
			src:  solid(9, 16, red), e: effect.State{Zoom: 1, ShakeX: effect.MaxShakePixels},
			// 余白なしの横幅は 50.6px。左端は 54.7（ずらすと 66.7）。x=60 はずらさなければ赤、ずらすと黒。
			wantAt: map[image.Point]color.RGBA{{60, 45}: black, {70, 45}: red, {80, 45}: red},
		},
		{
			name: "フラッシュ 0 は変化なし",
			src:  solid(32, 18, red), e: effect.State{Zoom: 1, FlashAlpha: 0},
			wantAt: map[image.Point]color.RGBA{{80, 45}: red},
		},
		{
			name: "フラッシュ 0.5 は白との中間（余白も明るくなる）",
			src:  solid(9, 16, red), e: effect.State{Zoom: 1, FlashAlpha: 0.5},
			wantAt: map[image.Point]color.RGBA{
				{80, 45}: {(200 + 255 + 1) / 2, (40 + 255 + 1) / 2, (40 + 255 + 1) / 2, 255},
				{2, 45}:  {128, 128, 128, 255},
			},
		},
		{
			name: "フラッシュ 1 は全面白",
			src:  solid(9, 16, red), e: effect.State{Zoom: 1, FlashAlpha: 1},
			wantAt: map[image.Point]color.RGBA{{0, 0}: white, {80, 45}: white, {159, 89}: white, {2, 45}: white},
		},
	}
	r := New()
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r.Draw(dst, tt.src, tt.e)
			for p, want := range tt.wantAt {
				if got := dst.RGBAAt(p.X, p.Y); got != want {
					t.Errorf("(%d,%d) = %v, want %v", p.X, p.Y, got, want)
				}
			}
		})
	}
}

func TestDrawBilinear(t *testing.T) {
	// 2×1 の黒と白を 8 倍に拡大すると、中央は双線形補間の中間色、両端は端の色になる。
	src := image.NewRGBA(image.Rect(0, 0, 2, 1))
	src.SetRGBA(0, 0, black)
	src.SetRGBA(1, 0, white)
	dst := image.NewRGBA(image.Rect(0, 0, 16, 8))
	New().Draw(dst, src, effect.State{Zoom: 1})
	// 上下の余白（縦 8 のうち 2×1 は 16×8 に収まらず高さ 8、幅 16 で全面）。
	left, mid, right := dst.RGBAAt(0, 4), dst.RGBAAt(7, 4), dst.RGBAAt(15, 4)
	if left.R != 0 || right.R != 255 {
		t.Errorf("端の色: left=%v right=%v", left, right)
	}
	if mid.R < 100 || mid.R > 150 {
		t.Errorf("中央は中間色のはず: %v", mid)
	}
	for x := 1; x < 16; x++ {
		if dst.RGBAAt(x, 4).R < dst.RGBAAt(x-1, 4).R {
			t.Errorf("x=%d で単調増加でない", x)
		}
	}
}

func TestDrawEmptyAndAlpha(t *testing.T) {
	dst := solid(8, 8, white)
	New().Draw(dst, image.NewRGBA(image.Rect(0, 0, 0, 0)), effect.State{Zoom: 1})
	if got := dst.RGBAAt(4, 4); got != black {
		t.Errorf("空の画像は黒で塗る: %v", got)
	}
	// 透明な画像は黒の上に重なるので黒のまま。
	New().Draw(dst, solid(4, 4, color.RGBA{}), effect.State{Zoom: 1})
	if got := dst.RGBAAt(4, 4); got != black {
		t.Errorf("透明は黒のまま: %v", got)
	}
}

func TestToRGBA(t *testing.T) {
	rgba := solid(2, 2, red)
	if ToRGBA(rgba) != rgba {
		t.Error("*image.RGBA はそのまま返す")
	}
	g := image.NewGray(image.Rect(5, 5, 7, 6))
	g.SetGray(5, 5, color.Gray{Y: 10})
	out := ToRGBA(g)
	if out.Rect != image.Rect(0, 0, 2, 1) || out.RGBAAt(0, 0) != (color.RGBA{10, 10, 10, 255}) {
		t.Errorf("原点を (0,0) にそろえて変換する: %v %v", out.Rect, out.RGBAAt(0, 0))
	}
}

func benchDraw(b *testing.B, e effect.State) {
	src := solid(1920, 1080, red)
	for i := range src.Pix {
		src.Pix[i] = uint8(i * 7)
	}
	dst := image.NewRGBA(image.Rect(0, 0, 1280, 720))
	r := New()
	r.Draw(dst, src, e) // バッファを確保しておく
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		r.Draw(dst, src, e)
	}
}

func BenchmarkDraw1280x720(b *testing.B) {
	benchDraw(b, effect.State{Zoom: 1 + effect.MaxZoomGain, ShakeX: 6, ShakeY: 4, FlashAlpha: 0.5})
}

func BenchmarkDraw1280x720NoEffect(b *testing.B) { benchDraw(b, effect.State{Zoom: 1}) }
