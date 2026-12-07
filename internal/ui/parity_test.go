package ui

import (
	"image"
	"math"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/o-ga09/mad-maker/internal/effect"
	"github.com/o-ga09/mad-maker/internal/render"
)

// gradientImage は w×h の、色が滑らかに変わる画像（補間の違いが画素に出る）。
func gradientImage(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			o := y*img.Stride + x*4
			img.Pix[o], img.Pix[o+1], img.Pix[o+2], img.Pix[o+3] = clampByteInt(x*255/w), clampByteInt(y*255/h), clampByteInt((x+y)*255/(w+h)), 255
		}
	}
	return img
}

// addStripes は画像に、幅 period の縞（明暗の反転）を重ねる。
func addStripes(img *image.RGBA, period int) {
	for y := 0; y < img.Rect.Dy(); y++ {
		for x := 0; x < img.Rect.Dx(); x++ {
			if (x/period)%2 == 0 {
				o := y*img.Stride + x*4
				img.Pix[o], img.Pix[o+1], img.Pix[o+2] = 255-img.Pix[o], 255-img.Pix[o+1], 255-img.Pix[o+2]
			}
		}
	}
}

// diffStats は a と b の画素の差を返す：チャンネルごとの最大差と、差が thr を超えた画素の割合。
func diffStats(a, b *image.RGBA, thr int) (maxDiff int, overRatio float64) {
	n, over := 0, 0
	for y := 0; y < a.Rect.Dy(); y++ {
		for x := 0; x < a.Rect.Dx(); x++ {
			pa, pb := a.PixOffset(x, y), b.PixOffset(x, y)
			worst := 0
			for c := 0; c < 3; c++ {
				d := int(a.Pix[pa+c]) - int(b.Pix[pb+c])
				worst = max(worst, int(math.Abs(float64(d))))
			}
			maxDiff = max(maxDiff, worst)
			if worst > thr {
				over++
			}
			n++
		}
	}
	return maxDiff, float64(over) / float64(n)
}

// プレビュー（MyGo の描画。Tester は CPU で描く）と書き出し（internal/render）が、同じ入力から同じ見た目になること（NFR-02）。
// 許容差は測って決めた：余白のない構図では全画素の差が 2 以下（実測は 0〜1）。
// 余白のある構図では、画像の縁の 1 画素が半透明（アンチエイリアス）になるので、差が 8 を超える画素は全体の 0.3% 以下に限る（実測 0.15%）。
// 縮小（2560×1440、4000×3000 の縞つき）でも、CPU の描画では書き出しと同じ（実測 0〜1）。
// ただし MyGo の GPU 描画は、小さく縮めた画像を「半分ずつに縮めたコピー」から描く（docs/ui/image.md）ので、縮小では書き出し
// （2 点の双線形補間）と差が出うる。この環境では GPU を使えず測れていない（次の Issue 案として PR に書いた）。
// 実際の GPU での描画との差は、この環境（GPU なし）では測れていない。
const (
	parityMaxDiff    = 2     // 縁のない構図でのチャンネルごとの最大差
	parityEdgeThresh = 8     // 縁のある構図で「大きな差」とみなす値
	parityEdgeRatio  = 0.003 // 縁のある構図で、大きな差を超えてよい画素の割合
)

func TestPreviewMatchesExport(t *testing.T) {
	tests := []struct {
		name   string
		w, h   int
		stripe int // 0 でなければ、この幅の縞を重ねる（縮小のときの補間の違いが出るように）
		e      effect.State
		letter bool // 左右か上下に余白ができる（縁が画素の途中に来る）
	}{
		{"横長（16:9）", 640, 360, 0, effect.State{Zoom: 1}, false},
		{"縦長（左右が余白）", 360, 640, 0, effect.State{Zoom: 1}, true},
		{"正方形（左右が余白）", 400, 400, 0, effect.State{Zoom: 1}, true},
		{"横に長い（上下が余白）", 800, 200, 0, effect.State{Zoom: 1}, true},
		{"ズーム最大", 640, 360, 0, effect.State{Zoom: 1 + effect.MaxZoomGain}, false},
		{"シェイク", 640, 360, 0, effect.State{Zoom: 1, ShakeX: effect.MaxShakePixels, ShakeY: -6}, false},
		{"フラッシュ 0.5", 640, 360, 0, effect.State{Zoom: 1, FlashAlpha: 0.5}, false},
		{"フラッシュ 1", 640, 360, 0, effect.State{Zoom: 1, FlashAlpha: 1}, false},
		{"ズーム・シェイク・フラッシュ", 640, 360, 0, effect.State{Zoom: 1.1, ShakeX: 5, ShakeY: 3, FlashAlpha: 0.3}, false},
		// 縮小：実際の素材は大きな写真が多い。縞で補間（アンチエイリアス）の違いが出る。
		{"縮小 2560×1440（縞 4）", 2560, 1440, 4, effect.State{Zoom: 1}, false},
		{"縮小 4000×3000（縞 3・左右が余白）", 4000, 3000, 3, effect.State{Zoom: 1}, true},
		{"縮小 1920×1080 とズーム最大（縞 2）", 1920, 1080, 2, effect.State{Zoom: 1 + effect.MaxZoomGain, FlashAlpha: 0.2}, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			src := gradientImage(tc.w, tc.h)
			if tc.stripe > 0 {
				addStripes(src, tc.stripe)
			}
			bm := ui.NewBitmap(src)
			tt := ui.NewTester(func() {
				ui.Box().Style(styleSize(frameW, frameH)).Draw(func(p *ui.Painter, r ui.Rect) {
					p.Fill(r, ColorBlack, 0)
					paintFrame(p, r, bm, tc.e)
				})
			}, frameW, frameH)
			tt.Frame()
			got := tt.Image()
			want := image.NewRGBA(image.Rect(0, 0, frameW, frameH))
			render.New().Draw(want, src, tc.e)
			if tc.letter {
				if _, ratio := diffStats(got, want, parityEdgeThresh); ratio > parityEdgeRatio {
					t.Errorf("差が %d を超える画素が %.3f%%（上限 %.1f%%）", parityEdgeThresh, ratio*100, parityEdgeRatio*100)
				}
				return
			}
			if mx, _ := diffStats(got, want, 0); mx > parityMaxDiff {
				t.Errorf("最大差 %d（上限 %d）", mx, parityMaxDiff)
			}
		})
	}
}

func TestParityDetectsDifference(t *testing.T) {
	// 比較が実際に差を検出できること：エフェクトを変えれば差が出る。
	src := gradientImage(640, 360)
	bm := ui.NewBitmap(src)
	tt := ui.NewTester(func() {
		ui.Box().Style(styleSize(frameW, frameH)).Draw(func(p *ui.Painter, r ui.Rect) {
			p.Fill(r, ColorBlack, 0)
			paintFrame(p, r, bm, effect.State{Zoom: 1})
		})
	}, frameW, frameH)
	tt.Frame()
	want := image.NewRGBA(image.Rect(0, 0, frameW, frameH))
	render.New().Draw(want, src, effect.State{Zoom: 1, FlashAlpha: 0.5})
	if mx, _ := diffStats(tt.Image(), want, 0); mx <= parityMaxDiff {
		t.Errorf("差を検出できない: %d", mx)
	}
}

func styleSize(w, h float32) s.Attr { return s.Of(s.Width(w), s.Height(h)) }
