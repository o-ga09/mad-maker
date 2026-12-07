package ui

import "image"

// Thumbnail は src を、長い辺が box 画素に収まるよう縮小した画像にする（アスペクト比を保つ）。
// 縮小は元の画素の平均（ボックスフィルター）なので、大きな写真でもちらつかない。src が box より小さければ拡大しない。
// 読み込み時に 1 回だけ作り、毎フレームは作らない（NFR-03）。
func Thumbnail(src *image.RGBA, box int) *image.RGBA {
	sw, sh := src.Rect.Dx(), src.Rect.Dy()
	if sw <= 0 || sh <= 0 || box <= 0 {
		return image.NewRGBA(image.Rect(0, 0, 1, 1))
	}
	w, h := sw, sh
	if sw > box || sh > box {
		if sw >= sh {
			w, h = box, max(1, sh*box/sw)
		} else {
			w, h = max(1, sw*box/sh), box
		}
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		y0, y1 := y*sh/h, max((y+1)*sh/h, y*sh/h+1)
		for x := 0; x < w; x++ {
			x0, x1 := x*sw/w, max((x+1)*sw/w, x*sw/w+1)
			var r, g, b, a, n int
			for yy := y0; yy < y1; yy++ {
				row := src.Pix[yy*src.Stride:]
				for xx := x0; xx < x1; xx++ {
					p := row[xx*4 : xx*4+4 : xx*4+4]
					r, g, b, a, n = r+int(p[0]), g+int(p[1]), b+int(p[2]), a+int(p[3]), n+1
				}
			}
			o := dst.Pix[y*dst.Stride+x*4:]
			o[0], o[1], o[2], o[3] = clampByteInt(r/n), clampByteInt(g/n), clampByteInt(b/n), clampByteInt(a/n)
		}
	}
	return dst
}

func clampByteInt(v int) uint8 { return uint8(min(max(v, 0), 255)) }
