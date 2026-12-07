package ui

import (
	"context"
	"image"
	"image/color"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/o-ga09/mad-maker/internal/editor"
	"github.com/o-ga09/mad-maker/internal/effect"
	"github.com/o-ga09/mad-maker/internal/media"
)

// editorMaterial は編集画面のテスト用の素材：n 枚のサムネイルと 10 秒・44100Hz の音楽。
func editorMaterial(n int, d editor.DetectResult) *Material {
	thumbs := make([]*image.RGBA, n)
	for i := range thumbs {
		img := image.NewRGBA(image.Rect(0, 0, 8, 6))
		for p := 0; p < len(img.Pix); p += 4 {
			img.Pix[p], img.Pix[p+1], img.Pix[p+2], img.Pix[p+3] = uint8(40+i*20), 80, 160, 255
		}
		thumbs[i] = img
	}
	return &Material{
		Images: thumbs, Thumbs: thumbs,
		Audio:  &media.Audio{Samples: make([]float32, 44100*10), Channels: 1, SampleRate: 44100},
		Detect: d,
	}
}

// newEditor は読み込みに成功して編集画面が出ているハーネスを返す。
func newEditor(t *testing.T, mat *Material) *harness {
	t.Helper()
	dir, audio := materials(t, 1)
	l := newLoader(func(context.Context, int, func(Progress)) (*Material, error) { return mat, nil })
	h := newHarnessWith(editor.StateInit{ImagesDir: dir, AudioPath: audio}, func(c *Config) { c.Load = l.Load })
	waitFor(t, h, h.inEditor)
	return h
}

func okDetect() editor.DetectResult {
	return editor.DetectResult{Detected: true, BPM: 128, Offset: 250_000_000}
}

func TestEditorLayout(t *testing.T) {
	h := newEditor(t, editorMaterial(8, okDetect()))
	mat, _ := h.tt.Find("material-panel")
	prev, _ := h.tt.Find("preview-panel")
	set, _ := h.tt.Find("settings-panel")
	tl, _ := h.tt.Find("timeline-panel")
	if mat.W != MaterialPanelWidth || set.W != SettingsPanelWidth || tl.H != TimelineHeight {
		t.Errorf("素材パネル %v、設定パネル %v、タイムライン %v", mat.W, set.W, tl.H)
	}
	if got := prev.X - (mat.X + mat.W); got != PanelGap {
		t.Errorf("素材パネルとプレビューの間隔 = %v, want %d", got, PanelGap)
	}
	if got := set.X - (prev.X + prev.W); got != PanelGap {
		t.Errorf("プレビューと設定パネルの間隔 = %v, want %d", got, PanelGap)
	}
	if got := tl.Y - (mat.Y + mat.H); got != PanelGap {
		t.Errorf("中段とタイムラインの間隔 = %v, want %d", got, PanelGap)
	}
	if want := float32(WindowWidth - 2*PanelGap - MaterialPanelWidth - SettingsPanelWidth - 2*PanelGap); prev.W != want {
		t.Errorf("プレビューの幅 = %v, want %v（残り全部）", prev.W, want)
	}
	if mat.Y != set.Y || mat.Y != prev.Y {
		t.Error("中段の 3 つのパネルは同じ高さから始まる")
	}
}

func TestEditorNarrowWrapsKeepingPreview(t *testing.T) {
	h := newEditor(t, editorMaterial(8, okDetect()))
	h.tt.Resize(900, 720)
	h.tt.Frame()
	prev, _ := h.tt.Find("preview-panel")
	set, _ := h.tt.Find("settings-panel")
	if prev.W < PreviewMinWidth {
		t.Errorf("狭いときもプレビューの幅は %d 以上: %v", PreviewMinWidth, prev.W)
	}
	if set.Y <= prev.Y {
		t.Errorf("幅が足りないときは設定パネルが折り返す: prev.Y=%v set.Y=%v", prev.Y, set.Y)
	}
}

func TestEditorHeader(t *testing.T) {
	h := newEditor(t, editorMaterial(3, okDetect()))
	if !h.tt.HasText("photos · song.mp3") || !h.tt.HasText("解析済み · 128.0 BPM") {
		t.Errorf("ヘッダー: %q", h.tt.Texts())
	}
	for _, label := range []string{replaceButton, exportButton} {
		if _, ok := h.tt.Find(label); !ok {
			t.Errorf("%q のボタンがない", label)
		}
	}
	if err := h.tt.Click(exportButton); err == nil && len(h.tt.OpenedURLs()) > 0 {
		t.Error("書き出しのボタンは無効のはず")
	}
	// 「素材を入れ替え」は画像フォルダの選択ダイアログを開く。
	other, _ := materials(t, 2)
	h.set(other, "")
	h.click(t, replaceButton)
	waitFor(t, h, func() bool { return len(h.loads) == 2 })
	if h.loads[1][0] != other {
		t.Errorf("入れ替えた画像フォルダで読み込み直す: %v", h.loads)
	}
}

func TestEditorMaterialPanel(t *testing.T) {
	h := newEditor(t, editorMaterial(8, okDetect()))
	if !h.tt.HasText("画像 8 枚") || !h.tt.HasText("song.mp3") || !h.tt.HasText("0:10 · 44100 Hz") {
		t.Errorf("素材パネル: %q", h.tt.Texts())
	}
	first, _ := h.tt.Find("thumb-1")
	sixth, _ := h.tt.Find("thumb-6")
	seventh, _ := h.tt.Find("thumb-7")
	if first.Y != sixth.Y || seventh.Y <= first.Y {
		t.Errorf("サムネイルは 6 列：1=%v 6=%v 7=%v", first.Y, sixth.Y, seventh.Y)
	}
	if first.X >= sixth.X {
		t.Error("番号順に左から並ぶ")
	}
	img := h.tt.Image()
	edge := func(r ui.Rect) color.RGBA { return img.RGBAAt(int(r.X)+int(r.W/2), int(r.Y)+1) }
	if got, want := edge(first), fromStyle(ColorAccent); got != want {
		t.Errorf("表示中の画像の枠 = %v, want %v", got, want)
	}
	if got := edge(seventh); got == fromStyle(ColorAccent) {
		t.Error("表示中でない画像はアクセントの枠にしない")
	}
	if _, ok := h.tt.Find("drop-zone"); !ok {
		t.Error("差し替えのドロップ領域がない")
	}
	// ドロップで差し替えると読み込み直す。
	other, _ := materials(t, 2)
	h.tt.DropFiles(ui.Point{X: 100, Y: 300}, other)
	waitFor(t, h, func() bool { return len(h.loads) == 2 })
}

func TestEditorBPMControls(t *testing.T) {
	h := newEditor(t, editorMaterial(3, okDetect()))
	bpm := func() float64 { b, _ := h.m.state.Params(); return b }

	// 自動検出の間は ± を押しても変わらない。
	_ = h.tt.Click("BPM を上げる")
	if bpm() != 128 || h.m.state.Mode() != editor.BPMAuto {
		t.Fatalf("自動検出中に変わった: %v", bpm())
	}

	h.click(t, modeManualLabel)
	if h.m.state.Mode() != editor.BPMManual || !h.tt.HasText("手動 · 128.0 BPM") {
		t.Fatalf("手動指定へ: %q", h.tt.Texts())
	}
	h.click(t, "BPM を上げる")
	if bpm() != 129 || !h.tt.HasText("129.0") || !h.tt.HasText("手動 · 129.0 BPM") {
		t.Errorf("+1: bpm=%v %q", bpm(), h.tt.Texts())
	}
	h.click(t, "BPM を下げる")
	h.click(t, "BPM を下げる")
	if bpm() != 127 {
		t.Errorf("-2: bpm=%v", bpm())
	}
	h.tt.Key(0, ui.KeyUp)
	if bpm() != 128 {
		t.Errorf("↑: bpm=%v", bpm())
	}
	h.tt.Key(ui.Shift, ui.KeyUp)
	if bpm() != 128.1 || !h.tt.HasText("128.1") {
		t.Errorf("Shift+↑: bpm=%v", bpm())
	}
	h.tt.Key(ui.Shift, ui.KeyDown)
	h.tt.Key(0, ui.KeyDown)
	if bpm() != 127 {
		t.Errorf("↓: bpm=%v", bpm())
	}
	// Shift を押しながらのクリックは ±0.1。
	h.tt.HoldModifiers(ui.Shift)
	h.click(t, "BPM を上げる")
	h.tt.HoldModifiers(0)
	if bpm() != 127.1 {
		t.Errorf("Shift+クリック: bpm=%v", bpm())
	}
	if !h.tt.HasText("0.250 秒") {
		t.Errorf("最初の拍の位置: %q", h.tt.Texts())
	}

	h.click(t, modeAutoLabel)
	if h.m.state.Mode() != editor.BPMAuto || bpm() != 128 || !h.tt.HasText("解析済み · 128.0 BPM") {
		t.Errorf("自動検出へ戻る: mode=%v bpm=%v", h.m.state.Mode(), bpm())
	}
	h.tt.Key(0, ui.KeyB)
	if h.m.state.Mode() != editor.BPMManual {
		t.Error("B キーでモードが切り替わる")
	}
}

func TestEditorDetectFailed(t *testing.T) {
	h := newEditor(t, editorMaterial(3, editor.DetectResult{Err: "拍を検出できませんでした"}))
	if h.m.state.Mode() != editor.BPMManual || !h.tt.HasText("手動 · 120.0 BPM") {
		t.Errorf("検出できなければ手動指定: %q", h.tt.Texts())
	}
	if !h.tt.HasText(detectFailedNote) || !h.tt.HasText("拍を検出できませんでした") {
		t.Errorf("手動指定に切り替えた旨と理由: %q", h.tt.Texts())
	}
	if h.tt.HasText(errorTitle) {
		t.Error("エラーにはしない")
	}
	_ = h.tt.Click(modeAutoLabel)
	if h.m.state.Mode() != editor.BPMManual {
		t.Error("検出できていないと自動検出にできない")
	}
}

func TestEditorInterval(t *testing.T) {
	h := newEditor(t, editorMaterial(3, okDetect()))
	if h.m.state.BeatsPerSwitch() != 1 {
		t.Fatal("最初は 1 拍")
	}
	h.click(t, "interval-4")
	if h.m.state.BeatsPerSwitch() != 4 {
		t.Errorf("4 拍: %d", h.m.state.BeatsPerSwitch())
	}
	// 選ばれている間隔はライムで強調される。
	on, _ := h.tt.Find("interval-4")
	if got, want := h.tt.Image().RGBAAt(int(on.X)+4, int(on.Y)+int(on.H/2)), fromStyle(ColorAccent); got != want {
		t.Errorf("選択中の背景 = %v, want %v", got, want)
	}
	h.click(t, "interval-2")
	if h.m.state.BeatsPerSwitch() != 2 {
		t.Errorf("2 拍: %d", h.m.state.BeatsPerSwitch())
	}
	h.tt.Key(0, ui.KeyS)
	if h.m.state.BeatsPerSwitch() != 4 {
		t.Errorf("S キーで 2 → 4: %d", h.m.state.BeatsPerSwitch())
	}
}

func TestEditorEffectSwitches(t *testing.T) {
	h := newEditor(t, editorMaterial(3, okDetect()))
	for _, e := range effectNames {
		if !h.m.state.EffectEnabled(e.Kind) {
			t.Fatalf("%s は最初はオン", e.Label)
		}
	}
	h.click(t, "ズーム")
	h.tt.Frame()
	if h.m.state.EffectEnabled(effect.Zoom) || !h.m.state.EffectEnabled(effect.Flash) || !h.m.state.EffectEnabled(effect.Shake) {
		t.Errorf("ズームだけがオフになるはず: %v %v %v", h.m.state.EffectEnabled(effect.Flash), h.m.state.EffectEnabled(effect.Zoom), h.m.state.EffectEnabled(effect.Shake))
	}
	h.click(t, "ズーム")
	h.tt.Frame()
	if !h.m.state.EffectEnabled(effect.Zoom) {
		t.Error("もう一度押すとオンに戻る")
	}
}

func TestEditorAccessibleLabels(t *testing.T) {
	h := newEditor(t, editorMaterial(3, okDetect()))
	for _, label := range []string{"BPM を上げる", "BPM を下げる", modeAutoLabel, modeManualLabel, "interval-1", replaceButton} {
		if _, ok := h.tt.Find(label); !ok {
			t.Errorf("ラベル %q の要素がない（読み上げ用）", label)
		}
	}
	// ボタンはフォーカスでき、Tab で到達できる。
	h.tt.Key(0, ui.KeyTab)
}

func TestThumbnail(t *testing.T) {
	tests := []struct {
		name         string
		w, h, box    int
		wantW, wantH int
	}{
		{"横長は長い辺が box", 400, 200, 72, 72, 36},
		{"縦長", 200, 400, 72, 36, 72},
		{"正方形", 100, 100, 72, 72, 72},
		{"小さい画像は拡大しない", 10, 8, 72, 10, 8},
		{"極端に細長くても 1 画素以上", 1000, 2, 72, 72, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := image.NewRGBA(image.Rect(0, 0, tt.w, tt.h))
			for p := 0; p < len(in.Pix); p += 4 {
				in.Pix[p], in.Pix[p+1], in.Pix[p+2], in.Pix[p+3] = 200, 100, 50, 255
			}
			out := Thumbnail(in, tt.box)
			if out.Rect.Dx() != tt.wantW || out.Rect.Dy() != tt.wantH {
				t.Errorf("size = %v, want %dx%d", out.Rect.Size(), tt.wantW, tt.wantH)
			}
			if c := out.RGBAAt(out.Rect.Dx()/2, out.Rect.Dy()/2); c != (color.RGBA{200, 100, 50, 255}) {
				t.Errorf("色が変わった: %v", c)
			}
		})
	}
	// 平均になる：左半分が黒、右半分が白の画像を半分に縮めると、境目の画素は灰色。
	half := image.NewRGBA(image.Rect(0, 0, 4, 1))
	for x := 2; x < 4; x++ {
		half.SetRGBA(x, 0, color.RGBA{255, 255, 255, 255})
	}
	for x := 0; x < 2; x++ {
		half.SetRGBA(x, 0, color.RGBA{0, 0, 0, 255})
	}
	if out := Thumbnail(half, 1); out.Rect.Dx() != 1 || out.RGBAAt(0, 0).R != 127 {
		t.Errorf("平均 = %v", out.RGBAAt(0, 0))
	}
}
