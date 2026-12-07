package ui

import (
	"context"
	"image"
	"image/color"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/o-ga09/mad-maker/internal/editor"
	"github.com/o-ga09/mad-maker/internal/effect"
)

var imageColors = []color.RGBA{{200, 30, 30, 255}, {30, 200, 30, 255}, {30, 30, 200, 255}, {200, 200, 30, 255}}

// previewMaterial は色の違う 16:9 の画像 4 枚と、120 BPM（0.5 秒/拍）で最初の拍が 0 秒の、10 秒の音楽。
func previewMaterial() *Material {
	m := editorMaterial(len(imageColors), editor.DetectResult{Detected: true, BPM: 120})
	for i, c := range imageColors {
		img := image.NewRGBA(image.Rect(0, 0, 160, 90))
		for p := 0; p < len(img.Pix); p += 4 {
			img.Pix[p], img.Pix[p+1], img.Pix[p+2], img.Pix[p+3] = c.R, c.G, c.B, c.A
		}
		m.Images[i] = img
	}
	m.Names = []string{"/p/a.png", "/p/b.png", "/p/c.png", "/p/d.png"}
	return m
}

// advance はテスターの時計を進めてフレームを回す（再生位置は tr で決める。フレーム数では決まらない）。
func (h *harness) advance(d time.Duration) { h.tt.Advance(d) }

func TestPreviewHUDFollowsAudioPosition(t *testing.T) {
	h := newEditor(t, previewMaterial())
	if !h.tt.HasText("00:00.000 / 0:10") || !h.tt.HasText("BPM 120.0 · 拍 1") || !h.tt.HasText("a.png  1 / 4") {
		t.Fatalf("最初の HUD: %q", h.tt.Texts())
	}
	h.click(t, playLabel)
	if !h.tr.Playing() {
		t.Fatal("再生ボタンで再生が始まらない")
	}
	h.tr.setPos(1200 * time.Millisecond)
	h.advance(16 * time.Millisecond)
	for _, want := range []string{"00:01.200 / 0:10", "BPM 120.0 · 拍 3", "c.png  3 / 4", "0:01"} {
		if !h.tt.HasText(want) {
			t.Errorf("1.2 秒の HUD に %q がない: %q", want, h.tt.Texts())
		}
	}
	// フレームをいくら進めても、音声の位置が動かなければ表示は変わらない（フレーム数で時間を数えない）。
	for i := 0; i < 60; i++ {
		h.advance(16 * time.Millisecond)
	}
	if !h.tt.HasText("00:01.200 / 0:10") {
		t.Errorf("音声の位置が同じなのに HUD が変わった: %q", h.tt.Texts())
	}
	h.tr.setPos(2300 * time.Millisecond)
	h.advance(16 * time.Millisecond)
	if !h.tt.HasText("00:02.300 / 0:10") || !h.tt.HasText("拍 5") || !h.tt.HasText("a.png  1 / 4") {
		t.Errorf("2.3 秒（拍 5 で 4 枚を一巡して 1 枚目）: %q", h.tt.Texts())
	}
}

func TestPreviewDrawsImageAndLetterbox(t *testing.T) {
	h := newEditor(t, previewMaterial())
	for _, e := range effectNames {
		h.click(t, e.Label) // エフェクトをすべてオフ：画像の色がそのまま出る
	}
	h.tt.Frame()
	stage, ok := h.tt.Find("preview-stage")
	if !ok {
		t.Fatal("プレビューの枠がない")
	}
	cx, cy := int(stage.X+stage.W/2), int(stage.Y+stage.H/2)
	img := h.tt.Image()
	check := func(pos time.Duration, want color.RGBA) {
		t.Helper()
		h.tr.setPos(pos)
		h.click(t, playLabel)
		h.advance(16 * time.Millisecond)
		h.click(t, pauseLabel)
		h.tt.Frame()
		if got := h.tt.Image().RGBAAt(cx, cy); got != want {
			t.Errorf("%v の中心 = %v, want %v", pos, got, want)
		}
	}
	_ = img
	check(100*time.Millisecond, imageColors[0])
	check(600*time.Millisecond, imageColors[1])
	check(1100*time.Millisecond, imageColors[2])
	// 16:9 の枠の外（枠の上端より上）は黒。
	frameH := stage.W * 9 / 16
	if frameH < stage.H {
		y := int(stage.Y + (stage.H-frameH)/2 - 3)
		if got := h.tt.Image().RGBAAt(cx, y); got != (color.RGBA{0, 0, 0, 255}) {
			t.Errorf("枠の外の余白 = %v, want 黒", got)
		}
	}
}

func TestPreviewSeekAndEnd(t *testing.T) {
	h := newEditor(t, previewMaterial())
	h.click(t, forwardLabel)
	if h.tr.Position() != 5*time.Second || !h.tt.HasText("00:05.000 / 0:10") {
		t.Fatalf("5 秒進む: pos=%v %q", h.tr.Position(), h.tt.Texts())
	}
	h.tt.Key(0, ui.KeyLeft)
	h.tt.Key(0, ui.KeyLeft)
	if h.tr.Position() != 0 {
		t.Errorf("0 未満にはしない: %v", h.tr.Position())
	}
	h.tt.Key(0, ui.KeyRight)
	h.tr.setPos(7 * time.Second)
	h.click(t, forwardLabel) // 曲の長さを超えるので曲の終わりで止まる（D-04）
	if h.tr.Position() != 10*time.Second || h.tr.Playing() || !h.tt.HasText("00:10.000 / 0:10") {
		t.Errorf("曲の終わり: pos=%v playing=%v %q", h.tr.Position(), h.tr.Playing(), h.tt.Texts())
	}
	// 終わりまで来たあとに再生すると先頭から（ループはしない）。
	h.tt.Key(0, ui.KeySpace)
	if h.tr.Position() != 0 || !h.tr.Playing() {
		t.Errorf("終わりから再生すると先頭から: pos=%v playing=%v", h.tr.Position(), h.tr.Playing())
	}
	h.tt.Key(0, ui.KeySpace)
	if h.tr.Playing() {
		t.Error("Space で一時停止")
	}
}

func TestPreviewStopsAtEndWhilePlaying(t *testing.T) {
	h := newEditor(t, previewMaterial())
	h.click(t, playLabel)
	h.tr.setPos(9900 * time.Millisecond)
	h.advance(16 * time.Millisecond)
	h.tr.setPos(10 * time.Second)
	h.tr.stop() // 音声が終わりまで再生し終えた
	h.advance(32 * time.Millisecond)
	if !h.tt.HasText("00:10.000 / 0:10") || !h.tt.HasText(playLabel) {
		t.Errorf("曲の終わりで停止して再生ボタンに戻る: %q", h.tt.Texts())
	}
	plays := h.tr.plays
	h.advance(100 * time.Millisecond)
	if h.tr.plays != plays || h.tr.Playing() {
		t.Error("ループしてはいけない")
	}
}

func TestPreviewSettingsApplyWhilePlaying(t *testing.T) {
	h := newEditor(t, previewMaterial())
	h.click(t, playLabel)
	h.tr.setPos(1200 * time.Millisecond)
	h.advance(16 * time.Millisecond)
	if !h.tt.HasText("c.png  3 / 4") {
		t.Fatalf("1 拍ごと: %q", h.tt.Texts())
	}
	h.click(t, "interval-4") // 4 拍ごと：1.2 秒は 1 枚目のまま
	h.advance(16 * time.Millisecond)
	if !h.tt.HasText("a.png  1 / 4") {
		t.Errorf("間隔の変更がすぐ反映されない: %q", h.tt.Texts())
	}
	h.click(t, modeManualLabel)
	h.click(t, "BPM を上げる")
	h.advance(16 * time.Millisecond)
	if !h.tt.HasText("BPM 121.0") {
		t.Errorf("BPM の変更がすぐ反映されない: %q", h.tt.Texts())
	}
	if !h.tr.Playing() {
		t.Error("設定を変えても再生は続く")
	}
}

func TestPreviewEffectsAreMasked(t *testing.T) {
	h := newEditor(t, previewMaterial())
	active := func() bool {
		for ms := 0; ms < 10000; ms += 37 {
			f, err := h.m.frameAt(time.Duration(ms) * time.Millisecond)
			if err != nil {
				t.Fatal(err)
			}
			if f.Effect != (effect.State{Zoom: 1}) {
				return true
			}
		}
		return false
	}
	if !active() {
		t.Fatal("オンのときは、どこかの拍でエフェクトがかかるはず")
	}
	for _, e := range effectNames {
		h.click(t, e.Label)
	}
	h.tt.Frame()
	if active() {
		t.Error("すべてオフならエフェクトはかからない（割り当て規則は変えない）")
	}
}

func TestPreviewReloadReleasesPlayback(t *testing.T) {
	h := newEditor(t, previewMaterial())
	h.click(t, playLabel)
	old := h.tr
	other, _ := materials(t, 1)
	h.tt.DropFiles(ui.Point{X: 100, Y: 300}, other)
	if !old.closed {
		t.Error("素材を入れ替えたら、前の再生を手放す")
	}
}

// BenchmarkPreviewFrame は再生中の 1 フレーム（位置の読み取り・HUD の更新・描き直しの記録）の時間と確保を測る。
// 1280×720 の画像で、Tester の描画は GPU ではなく CPU 側の記録まで（実際の描画時間は GPU 上で別に測る）。
func BenchmarkPreviewFrame(b *testing.B) {
	mat := previewMaterial()
	for i := range mat.Images {
		mat.Images[i] = image.NewRGBA(image.Rect(0, 0, 1280, 720))
	}
	dir, audio := benchMaterials(b)
	h := &harness{asked: make(chan struct{}, 8), tr: &fakeTransport{}}
	l := newLoader(func(context.Context, int, func(Progress)) (*Material, error) { return mat, nil })
	cfg := Config{
		Init: editor.StateInit{ImagesDir: dir, AudioPath: audio}, Quit: func() {}, Load: l.Load,
		CountImages:  func(string) (int, error) { return 4, nil },
		NewTransport: func(*mediaAudio) Transport { return h.tr },
	}
	view, _ := newRoot(cfg)
	tt := ui.NewTester(view, WindowWidth, WindowHeight)
	for i := 0; i < 3000 && !h.inEditorTester(tt); i++ {
		tt.Frame()
		time.Sleep(time.Millisecond)
	}
	if !h.inEditorTester(tt) {
		b.Fatal("編集画面にならない")
	}
	if err := tt.Click(playLabel); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		h.tr.setPos(time.Duration(i%9000) * time.Millisecond)
		tt.Frame()
	}
}

func TestEffectKindCountMatches(t *testing.T) {
	if effectKindCount != len(effectNames)+1 {
		t.Errorf("effectKindCount = %d, want %d（スイッチの数 + None）", effectKindCount, len(effectNames)+1)
	}
	var s editor.State
	for _, e := range effectNames {
		if int(e.Kind) >= effectKindCount {
			t.Errorf("%s の添字 %d が effectOn の範囲外", e.Label, e.Kind)
		}
		_ = s.EffectEnabled(e.Kind)
	}
}

// ビルダーが同じウィンドウの中で再実行されても、キー操作とエフェクトのスイッチが二重に効かない。
func TestRootRebuildDoesNotDoubleBind(t *testing.T) {
	dir, audio := materials(t, 1)
	l := newLoader(func(context.Context, int, func(Progress)) (*Material, error) { return previewMaterial(), nil })
	tr := &fakeTransport{}
	cfg := Config{
		Init: editor.StateInit{ImagesDir: dir, AudioPath: audio}, Quit: func() {}, Load: l.Load,
		CountImages:  func(string) (int, error) { return 1, nil },
		NewTransport: func(*mediaAudio) Transport { return tr },
	}
	view, m := newRoot(cfg)
	rebuild := ui.NewSignal(0)
	tt := ui.NewTester(func() { ui.Dynamic(func() { rebuild.Get(); view() }) }, WindowWidth, WindowHeight)
	h := &harness{tt: tt, m: m, tr: tr}
	waitFor(t, h, h.inEditor)

	rebuild.Set(1) // ルートのビルダーを同じウィンドウで再実行する
	tt.Frame()
	rebuild.Set(2)
	tt.Frame()
	if !h.inEditor() {
		t.Fatal("再実行しても状態が消えない")
	}
	h.click(t, modeManualLabel)
	before, _ := m.state.Params()
	tt.Key(ui.Shift, ui.KeyUp)
	if after, _ := m.state.Params(); after-before < 0.099 || after-before > 0.101 {
		t.Errorf("Shift+↑ 1 回で %v → %v（0.1 だけ動くはず）", before, after)
	}
	tt.Key(0, ui.KeySpace)
	tt.Key(0, ui.KeySpace)
	if tr.plays != 1 {
		t.Errorf("Space の登録が二重になっている: plays=%d", tr.plays)
	}
	h.click(t, "ズーム")
	tt.Frame()
	if m.state.EffectEnabled(effect.Zoom) {
		t.Error("スイッチを 1 回押したらオフになるはず（Effect が二重なら戻ってしまう）")
	}
	if l.count() != 1 {
		t.Errorf("読み込みは 1 回だけ: %d", l.count())
	}
}

// ボタンをクリックしたあとも、Space は再生 / 一時停止になる（フォーカスがボタンに残らない。7.3）。
func TestSpaceAfterButtonClick(t *testing.T) {
	h := newEditor(t, previewMaterial())
	for _, label := range []string{forwardLabel, backLabel, "BPM を上げる", modeManualLabel, "interval-2"} {
		h.click(t, label)
		h.tt.Frame()
		before := h.tr.Position()
		wasPlaying := h.tr.Playing()
		h.tt.Key(0, ui.KeySpace)
		h.tt.Frame()
		if h.tr.Playing() == wasPlaying {
			t.Errorf("%q をクリックしたあと Space で再生 / 一時停止が切り替わらない", label)
		}
		if h.tr.Position() != before {
			t.Errorf("%q をクリックしたあと Space がボタンを押した: %v → %v", label, before, h.tr.Position())
		}
	}
}
