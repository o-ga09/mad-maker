//go:build ignore

// icon.go は resources/icon.png（アプリのアイコン）を作る。外部の素材は使わず、コードだけで描く（ライセンスの問題がない）。
// MyGo は resources の Go ファイルをアプリに含めない。実行：go run resources/icon.go
package main

import (
	"image"
	"image/color"
	"image/png"
	"log"
	"os"
)

const (
	size  = 1024
	scale = 4 // 縁をなめらかにするため、4 倍の大きさで描いてから縮める
)

var (
	background = color.RGBA{0x14, 0x14, 0x14, 0xff} // デザインの背景色
	lime       = color.RGBA{0xc4, 0xe8, 0x40, 0xff} // デザインのアクセント（ライム）
)

// inRoundedRect は (x, y) が、角の半径 r の角丸四角形（0,0〜w,h）の中にあるか。
func inRoundedRect(x, y, w, h, r float64) bool {
	cx := min(max(x, r), w-r)
	cy := min(max(y, r), h-r)
	dx, dy := x-cx, y-cy
	return dx*dx+dy*dy <= r*r
}

func main() {
	// 拍に合わせて切り替わるイメージ：高さの違う 5 本のライムの棒（波形・拍の目盛り）を、暗い角丸の台座に並べる。
	heights := []float64{0.36, 0.62, 0.86, 0.5, 0.7}
	big := size * scale
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			var r, g, b, a int
			for sy := 0; sy < scale; sy++ {
				for sx := 0; sx < scale; sx++ {
					fx, fy := float64(x*scale+sx)+0.5, float64(y*scale+sy)+0.5
					c := color.RGBA{}
					if inRoundedRect(fx, fy, float64(big), float64(big), 0.22*float64(big)) {
						c = background
						barW, gap := 0.1*float64(big), 0.045*float64(big)
						total := 5*barW + 4*gap
						left := (float64(big) - total) / 2
						for i, h := range heights {
							bx := left + float64(i)*(barW+gap)
							bh := h * 0.62 * float64(big)
							top := (float64(big) - bh) / 2
							if fx >= bx && fx < bx+barW && inRoundedRect(fx-bx, fy-top, barW, bh, barW/2) {
								c = lime
							}
						}
					}
					r, g, b, a = r+int(c.R)*int(c.A), g+int(c.G)*int(c.A), b+int(c.B)*int(c.A), a+int(c.A)
				}
			}
			n := scale * scale
			if a == 0 {
				continue
			}
			// 半透明の縁は、色を不透明度で割り戻して（非乗算済みの）RGBA にする。
			img.Set(x, y, color.NRGBA{uint8(r / a), uint8(g / a), uint8(b / a), uint8(a / n)})
		}
	}
	f, err := os.Create("resources/icon.png")
	if err != nil {
		log.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		log.Fatal(err)
	}
	if err := f.Close(); err != nil {
		log.Fatal(err)
	}
}
