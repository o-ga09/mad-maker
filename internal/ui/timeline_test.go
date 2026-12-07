package ui

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/o-ga09/mad-maker/internal/media"
)

// timelineMaterial は previewMaterial を、長さ secs 秒の音楽と一定の振幅の波形にしたもの。
func timelineMaterial(secs int) *Material {
	m := previewMaterial()
	m.Audio = &media.Audio{Samples: make([]float32, 44100*secs), Channels: 1, SampleRate: 44100}
	m.Peaks = make([]float32, secs*PeaksPerSecond)
	for i := range m.Peaks {
		m.Peaks[i] = 0.5
	}
	return m
}

func countLabels(h *harness, prefix string) int {
	n := 0
	for _, l := range h.tt.Texts() {
		if strings.HasPrefix(l, prefix) {
			n++
		}
	}
	return n
}

func canvasRect(t *testing.T, h *harness) ui.Rect {
	t.Helper()
	r, ok := h.tt.Find("timeline-canvas")
	if !ok {
		t.Fatal("タイムラインの描画領域がない")
	}
	return r
}

func TestTimelineHeader(t *testing.T) {
	h := newEditor(t, timelineMaterial(40))
	for _, want := range []string{timelineTitle, "小節 1–8 · 拍 0–31", "フラッシュ", "ズーム", "シェイク"} {
		if !h.tt.HasText(want) {
			t.Errorf("見出し行に %q がない: %q", want, h.tt.Texts())
		}
	}
	h.tr.setPos(17 * time.Second)
	h.click(t, playLabel)
	h.advance(16 * time.Millisecond)
	if !h.tt.HasText("小節 9–16 · 拍 32–63") {
		t.Errorf("再生に合わせて表示範囲が送られる: %q", h.tt.Texts())
	}
}

func TestTimelineClipsAndRuler(t *testing.T) {
	h := newEditor(t, timelineMaterial(10))
	cv := canvasRect(t, h)
	// 10 秒・120 BPM・1 拍ごと：窓（16 秒）の中に 20 クリップ。1 つの幅は窓の 1/32。
	if n := countLabels(h, "clip-"); n != 20 {
		t.Errorf("クリップ = %d, want 20", n)
	}
	first, ok := h.tt.Find("clip-a")
	if !ok || first.X != cv.X || first.W < cv.W/32-2 || first.W > cv.W/32+1 {
		t.Errorf("先頭のクリップ: %v（canvas %v）", first, cv)
	}
	if got, want := h.tt.Image().RGBAAt(int(first.X)+3, int(first.Y)+int(first.H)/2), fromStyle(ClipColor(0)); got != want {
		t.Errorf("画像 1 のクリップの色 = %v, want %v", got, want)
	}
	second, _ := h.tt.Find("clip-b")
	if got, want := h.tt.Image().RGBAAt(int(second.X)+3, int(second.Y)+int(second.H)/2), fromStyle(ClipColor(1)); got != want {
		t.Errorf("画像 2 のクリップの色 = %v, want %v（6 色の循環）", got, want)
	}
	for i := 1; i <= 8; i++ {
		if !h.tt.HasExactText(itoa(i)) {
			t.Errorf("小節番号 %d がない", i)
		}
	}
	// 切り替え間隔を変えると描き直す：4 拍ごと → 5 クリップ。
	h.click(t, "interval-4")
	h.tt.Frame()
	if n := countLabels(h, "clip-"); n != 5 {
		t.Errorf("4 拍ごとのクリップ = %d, want 5", n)
	}
}

func itoa(i int) string { return strconv.Itoa(i) }

func TestTimelineEffectTrack(t *testing.T) {
	h := newEditor(t, timelineMaterial(10))
	if countLabels(h, "mark-") == 0 {
		t.Fatal("エフェクトの記号が 1 つもない")
	}
	if countLabels(h, "mark-0-") != 1 {
		t.Errorf("小節の頭（拍 0）は強いエフェクトが必ず割り当てられる: %q", h.tt.Texts())
	}
	h.click(t, "ズーム")
	h.tt.Frame()
	if countLabels(h, "mark-") == 0 || countLabelsSuffix(h, "-Z") != 0 {
		t.Errorf("ズームをオフにしたら Z は表示しない: %q", h.tt.Texts())
	}
	for _, e := range []string{"フラッシュ", "シェイク"} {
		h.click(t, e)
	}
	h.tt.Frame()
	if n := countLabels(h, "mark-"); n != 0 {
		t.Errorf("すべてオフなら記号は出ない: %d", n)
	}
}

func countLabelsSuffix(h *harness, suffix string) int {
	n := 0
	for _, l := range h.tt.Texts() {
		if strings.HasPrefix(l, "mark-") && strings.HasSuffix(l, suffix) {
			n++
		}
	}
	return n
}

func TestTimelinePlayhead(t *testing.T) {
	h := newEditor(t, timelineMaterial(40))
	cv := canvasRect(t, h)
	ph, ok := h.tt.Find("playhead")
	if !ok || ph.X != cv.X {
		t.Fatalf("最初は左端: %v（canvas %v）", ph, cv)
	}
	h.click(t, playLabel)
	h.tr.setPos(4 * time.Second)
	h.advance(16 * time.Millisecond)
	ph, _ = h.tt.Find("playhead")
	if want := cv.X + cv.W/4; ph.X < want-1 || ph.X > want+1 {
		t.Errorf("4 秒（窓の 1/4）の再生ヘッド x = %v, want %v", ph.X, want)
	}
	if got := h.tt.Image().RGBAAt(int(ph.X+1), int(cv.Y+cv.H/2)); got != fromStyle(ColorAccent) {
		t.Errorf("再生ヘッドはライム: %v", got)
	}
	// 2 ページ目（16〜32 秒）では、また窓の左から。
	h.tr.setPos(20 * time.Second)
	h.advance(16 * time.Millisecond)
	ph, _ = h.tt.Find("playhead")
	if want := cv.X + cv.W/4; ph.X < want-1 || ph.X > want+1 {
		t.Errorf("20 秒（2 ページ目の 1/4）: x = %v, want %v", ph.X, want)
	}
}

func TestTimelineSeek(t *testing.T) {
	h := newEditor(t, timelineMaterial(10))
	cv := canvasRect(t, h)
	at := func(frac float32) ui.Point { return ui.Point{X: cv.X + cv.W*frac, Y: cv.Y + cv.H - 6} }
	h.tt.ClickAt(at(0.25))
	if got := h.tr.Position(); got < 3990*time.Millisecond || got > 4010*time.Millisecond {
		t.Errorf("窓の 1/4 をクリック → 4 秒: %v", got)
	}
	if !h.tt.HasText("00:04.000 / 0:10") && !h.tt.HasText("00:03.9") && !h.tt.HasText("00:04.0") {
		t.Errorf("HUD: %q", h.tt.Texts())
	}
	// ドラッグでも追従する。
	h.tt.Drag(at(0.1), at(0.3))
	if got := h.tr.Position(); got < 4790*time.Millisecond || got > 4810*time.Millisecond {
		t.Errorf("ドラッグの終点 0.3 → 4.8 秒: %v", got)
	}
	// 曲の終わり（10 秒 = 窓の 0.625）より右は、曲の長さに収めて停止する。
	h.tt.ClickAt(at(0.95))
	if h.tr.Position() != 10*time.Second || h.tr.Playing() {
		t.Errorf("曲の外をクリック → 曲の終わりで停止: pos=%v playing=%v", h.tr.Position(), h.tr.Playing())
	}
	// クリックしたあと、Space は再生 / 一時停止（フォーカスがタイムラインに残らない）。
	h.tt.Key(0, ui.KeySpace)
	h.tt.Frame()
	if !h.tr.Playing() {
		t.Error("タイムラインをクリックしたあとの Space で再生が始まらない")
	}
}

func TestTimelineWaveform(t *testing.T) {
	h := newEditor(t, timelineMaterial(10))
	cv := canvasRect(t, h)
	y := int(cv.Y) + waveTop + int(cv.H-waveTop)/2
	img := h.tt.Image()
	inSong := img.RGBAAt(int(cv.X+cv.W*0.25), y)
	pastEnd := img.RGBAAt(int(cv.X+cv.W*0.9), y)
	if inSong != fromStyle(ColorTextMuted) {
		t.Errorf("曲の中の波形 = %v, want %v", inSong, fromStyle(ColorTextMuted))
	}
	if pastEnd == fromStyle(ColorTextMuted) {
		t.Error("曲の終わりより右に波形は出さない")
	}
	// 振幅 0.5 → 波形の高さは領域の半分。上端の少し外は波形でない。
	h2 := (cv.H - waveTop)
	if got := img.RGBAAt(int(cv.X+cv.W*0.25), int(cv.Y)+waveTop+int(h2*0.1)); got == fromStyle(ColorTextMuted) {
		t.Error("振幅 0.5 の波形が領域いっぱいに出ている")
	}
}

func TestDefaultLoadComputesPeaksOnce(t *testing.T) {
	root := t.TempDir()
	writePNG(t, root+"/1.png")
	wav := t.TempDir() + "/a.wav"
	writeWAV(t, wav, 5, true, 120)
	mat, err := DefaultLoad(t.Context(), root, wav, func(Progress) {})
	if err != nil {
		t.Fatal(err)
	}
	if n := len(mat.Peaks); n < 5*PeaksPerSecond-3 || n > 5*PeaksPerSecond+3 {
		t.Errorf("波形のデータ = %d 個, want 約 %d", n, 5*PeaksPerSecond)
	}
	var mx float32
	for _, p := range mat.Peaks {
		mx = max(mx, p)
	}
	if mx < 0.5 {
		t.Errorf("クリック音の振幅が波形に出ていない: %v", mx)
	}
}

// ボタンを押さずにタイムラインの上を動かしても（ホバー）、シークしない。
func TestTimelineHoverDoesNotSeek(t *testing.T) {
	h := newEditor(t, timelineMaterial(10))
	cv := canvasRect(t, h)
	h.tr.setPos(2 * time.Second)
	for _, f := range []float32{0.1, 0.4, 0.8} {
		h.tt.MoveTo(ui.Point{X: cv.X + cv.W*f, Y: cv.Y + cv.H - 6})
		if err := h.tt.Hover("timeline-canvas"); err != nil {
			t.Fatal(err)
		}
	}
	if got := h.tr.Position(); got != 2*time.Second {
		t.Errorf("ホバーでシークした: %v", got)
	}
	// 右ボタン（Button != 0）の押下ではシークしない。
	h.tt.RightClickAt(ui.Point{X: cv.X + cv.W*0.5, Y: cv.Y + cv.H - 6})
	if got := h.tr.Position(); got != 2*time.Second {
		t.Errorf("右クリックでシークした: %v", got)
	}
}
