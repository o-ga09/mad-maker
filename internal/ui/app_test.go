package ui

import (
	"image/color"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func newTester(cfg Config) *ui.Tester {
	return ui.NewTester(Root(cfg), WindowWidth, WindowHeight)
}

func rgba(c color.Color) color.RGBA {
	return color.RGBAModel.Convert(c).(color.RGBA)
}

func fromStyle(c s.Color) color.RGBA { return color.RGBA{c.R, c.G, c.B, c.A} }

func TestHeader(t *testing.T) {
	name := "song.mp3"
	tt := newTester(Config{Material: func() string { return name }, Quit: func() {}})
	tt.Frame()
	for _, want := range []string{WindowTitle, "song.mp3"} {
		if !tt.HasText(want) {
			t.Errorf("ヘッダーに %q がない: %q", want, tt.Texts())
		}
	}
	for _, label := range []string{"logo", "material", "actions"} {
		if _, ok := tt.Find(label); !ok {
			t.Errorf("ヘッダーに %q がない", label)
		}
	}
	logo, _ := tt.Find("logo")
	if logo.W != LogoSize || logo.H != LogoSize {
		t.Errorf("ロゴの台座の大きさ = %vx%v, want %d", logo.W, logo.H, LogoSize)
	}
	img := tt.Image()
	if got, want := rgba(img.At(WindowWidth/2, HeaderHeight/2)), fromStyle(ColorPanel); got != want {
		t.Errorf("ヘッダーの背景 = %v, want %v", got, want)
	}
	if got, want := rgba(img.At(WindowWidth/2, HeaderHeight+100)), fromStyle(ColorBackground); got != want {
		t.Errorf("ページの背景 = %v, want %v", got, want)
	}
	if got, want := rgba(img.At(int(logo.X)+LogoSize/2, int(logo.Y)+LogoSize-3)), fromStyle(ColorAccent); got != want {
		t.Errorf("ロゴの台座の色 = %v, want %v", got, want)
	}
}

func TestHeaderPlaceholder(t *testing.T) {
	tt := newTester(Config{Quit: func() {}})
	tt.Frame()
	if !tt.HasText(MaterialPlaceholder) {
		t.Errorf("素材がないときの表示がない: %q", tt.Texts())
	}
}

func TestEscQuits(t *testing.T) {
	modal := false
	quits := 0
	tt := newTester(Config{Modal: func() bool { return modal }, Quit: func() { quits++ }})
	tt.Key(0, ui.KeyEscape)
	if quits != 1 {
		t.Fatalf("Esc で終了要求が出ない: %d", quits)
	}
	modal = true
	tt.Key(0, ui.KeyEscape)
	if quits != 1 {
		t.Errorf("ダイアログ表示中の Esc で終了した: %d", quits)
	}
}
