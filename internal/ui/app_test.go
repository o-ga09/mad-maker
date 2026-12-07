package ui

import (
	"context"
	"errors"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/o-ga09/mad-maker/internal/editor"
	"github.com/o-ga09/mad-maker/internal/export"
	"github.com/o-ga09/mad-maker/internal/media"
)

func fromStyle(c s.Color) color.RGBA { return color.RGBA{c.R, c.G, c.B, c.A} }

// luminance は WCAG の相対輝度。
func luminance(c s.Color) float64 {
	lin := func(v uint8) float64 {
		f := float64(v) / 255
		if f <= 0.03928 {
			return f / 12.92
		}
		return math.Pow((f+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(c.R) + 0.7152*lin(c.G) + 0.0722*lin(c.B)
}

func contrast(a, b s.Color) float64 {
	la, lb := luminance(a), luminance(b)
	return (math.Max(la, lb) + 0.05) / (math.Min(la, lb) + 0.05)
}

// materials はテスト用の素材（画像 n 枚のフォルダと音楽ファイル）を作る。
func materials(t *testing.T, n int) (dir, audio string) {
	t.Helper()
	root := t.TempDir()
	dir = filepath.Join(root, "photos")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < n; i++ {
		if err := os.WriteFile(filepath.Join(dir, string(rune('a'+i))+".png"), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	audio = filepath.Join(root, "song.mp3")
	if err := os.WriteFile(audio, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	return dir, audio
}

type harness struct {
	exp        *fakeExport
	destExists bool
	exportErr  error
	tr         *fakeTransport
	m          *model
	tt         *ui.Tester
	quits      int
	loads      [][2]string
	mu         sync.Mutex
	images     string // 選択ダイアログが返す値（空ならキャンセル）。ダイアログは別 goroutine から呼ばれるので mu で守る
	audio      string
	asked      chan struct{} // ダイアログが呼ばれるたびに 1 つ送る
}

func newHarness(init editor.StateInit) *harness { return newHarnessWith(init, nil) }

// newHarnessWith は設定を modify で変えられる newHarness。Load の既定は、中止されるまで終わらない偽の読み込み。
func newHarnessWith(init editor.StateInit, modify func(*Config)) *harness {
	h := &harness{asked: make(chan struct{}, 8), tr: &fakeTransport{}, exp: &fakeExport{}}
	cfg := Config{
		Init:          init,
		Quit:          func() { h.quits++ },
		PickImagesDir: func() (string, bool) { return h.answer(&h.images) },
		PickAudioFile: func() (string, bool) { return h.answer(&h.audio) },
		CountImages: func(dir string) (int, error) {
			entries, err := os.ReadDir(dir)
			return len(entries), err
		},
		OnLoad:       func(i, a string) { h.loads = append(h.loads, [2]string{i, a}) },
		NewTransport: func(*media.Audio) Transport { return h.tr },
		FindFFmpeg:   func() (string, error) { return "ffmpeg", nil },
		StartExport:  func(o export.Options) (ExportSession, error) { return h.startExport(o) },
		FileExists:   func(string) (bool, error) { return h.destExists, nil },
		Load: func(ctx context.Context, _, _ string, _ func(Progress)) (*Material, error) {
			<-ctx.Done()
			return nil, ctx.Err()
		},
	}
	if modify != nil {
		modify(&cfg)
	}
	view, m := newRoot(cfg)
	h.m = m
	h.tt = ui.NewTester(view, WindowWidth, WindowHeight)
	h.tt.Frame()
	return h
}

func TestHeader(t *testing.T) {
	h := newHarness(editor.StateInit{})
	if !h.tt.HasText(WindowTitle) || !h.tt.HasText(MaterialPlaceholder) {
		t.Errorf("ヘッダーの文字がない: %q", h.tt.Texts())
	}
	for _, label := range []string{"logo", "material", "actions"} {
		if _, ok := h.tt.Find(label); !ok {
			t.Errorf("ヘッダーに %q がない", label)
		}
	}
	logo, _ := h.tt.Find("logo")
	if logo.W != LogoSize || logo.H != LogoSize {
		t.Errorf("ロゴの台座の大きさ = %vx%v, want %d", logo.W, logo.H, LogoSize)
	}
	img := h.tt.Image()
	if got, want := img.RGBAAt(WindowWidth/2, HeaderHeight/2), fromStyle(ColorPanel); got != want {
		t.Errorf("ヘッダーの背景 = %v, want %v", got, want)
	}
	if got, want := img.RGBAAt(int(logo.X)+LogoSize/2, int(logo.Y)+LogoSize-3), fromStyle(ColorAccent); got != want {
		t.Errorf("ロゴの台座の色 = %v, want %v", got, want)
	}
}

func TestEscQuits(t *testing.T) {
	modal := false
	quits := 0
	tt := ui.NewTester(Root(Config{Modal: func() bool { return modal }, Quit: func() { quits++ }}), WindowWidth, WindowHeight)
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

func TestWaitingScreenInitial(t *testing.T) {
	h := newHarness(editor.StateInit{})
	for _, want := range []string{WaitingHeading, imagesCardTitle, audioCardTitle, imagesCardHint, audioCardHint, commandLineTitle, commandLineSample} {
		if !h.tt.HasText(want) {
			t.Errorf("素材待ち画面に %q がない: %q", want, h.tt.Texts())
		}
	}
	if !h.tt.HasExactText(statusWaiting) || h.tt.HasExactText(statusReady) {
		t.Errorf("最初は 2 枚とも待機中のはず: %q", h.tt.Texts())
	}
}

func TestDropFlow(t *testing.T) {
	dir, audio := materials(t, 3)
	p := ui.Point{X: 600, Y: 400}

	t.Run("フォルダだけ → 画像フォルダが OK、音楽は待機中", func(t *testing.T) {
		h := newHarness(editor.StateInit{})
		if !h.tt.DropFiles(p, dir) {
			t.Fatal("ドロップを受け取らない")
		}
		if !h.tt.HasText("photos ・ 3 枚") || !h.tt.HasExactText(statusReady) || !h.tt.HasExactText(statusWaiting) {
			t.Errorf("表示: %q", h.tt.Texts())
		}
		if !h.tt.HasText(MaterialPlaceholder) && !h.tt.HasText("photos") {
			t.Errorf("ヘッダーの素材名: %q", h.tt.Texts())
		}
		if len(h.loads) != 0 || h.tt.HasText(loadingText) {
			t.Errorf("片方だけでは読み込まない: %v", h.loads)
		}
	})
	t.Run("音楽だけ", func(t *testing.T) {
		h := newHarness(editor.StateInit{})
		h.tt.DropFiles(p, audio)
		if !h.tt.HasText("song.mp3") || !h.tt.HasExactText(statusReady) || !h.tt.HasExactText(statusWaiting) || len(h.loads) != 0 {
			t.Errorf("表示: %q loads=%v", h.tt.Texts(), h.loads)
		}
	})
	t.Run("両方そろうと読み込み中へ進む", func(t *testing.T) {
		h := newHarness(editor.StateInit{})
		h.tt.DropFiles(p, dir)
		h.tt.DropFiles(p, audio)
		if !h.tt.HasText(loadingText) || len(h.loads) != 1 || h.loads[0] != [2]string{dir, audio} {
			t.Errorf("loading=%v loads=%v", h.tt.HasText(loadingText), h.loads)
		}
	})
	t.Run("1 回のドロップで両方", func(t *testing.T) {
		h := newHarness(editor.StateInit{})
		h.tt.DropFiles(p, dir, audio)
		if !h.tt.HasText(loadingText) || len(h.loads) != 1 {
			t.Errorf("loading=%v loads=%v", h.tt.HasText(loadingText), h.loads)
		}
	})
	t.Run("対応していないファイルは状態を変えず問題を出す", func(t *testing.T) {
		h := newHarness(editor.StateInit{})
		txt := filepath.Join(t.TempDir(), "a.txt")
		if err := os.WriteFile(txt, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		h.tt.DropFiles(p, txt)
		if !h.tt.HasText(ProblemText(editor.Problem{Kind: editor.ProblemUnsupportedFile})) || h.tt.HasExactText(statusReady) {
			t.Errorf("表示: %q", h.tt.Texts())
		}
		h.tt.DropFiles(p, dir)
		if h.tt.HasText(ProblemText(editor.Problem{Kind: editor.ProblemUnsupportedFile})) {
			t.Error("正しい素材を受け取ったら問題の表示は消える")
		}
	})
}

func TestCardColors(t *testing.T) {
	dir, _ := materials(t, 1)
	h := newHarness(editor.StateInit{})
	// 枠は上辺の中央で確かめる（外側 2px）。待機中は破線なので、枠の色は ready のときだけ確かめる。
	h.tt.DropFiles(ui.Point{X: 600, Y: 400}, dir)
	card, _ := h.tt.Find("images-card")
	img := h.tt.Image()
	if got, want := img.RGBAAt(int(card.X+card.W/2), int(card.Y)), fromStyle(ColorAccent); got != want {
		t.Errorf("OK のカードの枠 = %v, want %v（ライム）", got, want)
	}
}

func TestPickDialog(t *testing.T) {
	dir, audio := materials(t, 2)
	h := newHarness(editor.StateInit{})

	// キャンセル：状態は変わらない。
	h.click(t, "images-card")
	<-h.asked
	h.tt.Frame()
	if h.tt.HasExactText(statusReady) {
		t.Fatalf("キャンセルしたのに変わった: %q", h.tt.Texts())
	}

	h.set(dir, audio)
	h.click(t, "images-card")
	waitFor(t, h, func() bool { return h.tt.HasText("photos ・ 2 枚") })
	h.click(t, "audio-card")
	waitFor(t, h, func() bool { return h.tt.HasText(loadingText) })
	if len(h.loads) != 1 {
		t.Errorf("loads = %v", h.loads)
	}
}

// waitFor はダイアログの goroutine が結果を戻すのを、フレームを進めて待つ。
func waitFor(t *testing.T, h *harness, cond func() bool) {
	t.Helper()
	for i := 0; i < 3000 && !cond(); i++ {
		h.tt.Frame()
		time.Sleep(time.Millisecond)
	}
	if !cond() {
		t.Fatalf("条件を満たさない: %q", h.tt.Texts())
	}
}

func TestStartsLoadingWithArgs(t *testing.T) {
	dir, audio := materials(t, 1)
	h := newHarness(editor.StateInit{ImagesDir: dir, AudioPath: audio})
	if h.tt.HasText(WaitingHeading) || !h.tt.HasText(loadingText) {
		t.Errorf("引数で指定したら素材待ちを出さない: %q", h.tt.Texts())
	}
	if len(h.loads) != 1 || h.loads[0] != [2]string{dir, audio} {
		t.Errorf("loads = %v", h.loads)
	}
	if !h.tt.HasText("song.mp3") {
		t.Errorf("ヘッダーの素材名: %q", h.tt.Texts())
	}
}

func TestContrast(t *testing.T) {
	pairs := []struct {
		name   string
		fg, bg s.Color
	}{
		{"本文 / パネル", ColorText, ColorPanel},
		{"補助 / パネル", ColorTextMuted, ColorPanel},
		{"本文 / 背景", ColorText, ColorBackground},
		{"補助 / 背景", ColorTextMuted, ColorBackground},
		{"OK ラベル", ColorOnAccent, ColorAccent},
		{"待機中ラベル", ColorTextMuted, ColorCard},
		{"本文 / カード", ColorText, ColorCard},
		{"エラー / エラー背景", ColorError, ColorErrorBg},
		{"本文 / エラー背景", ColorText, ColorErrorBg},
		{"補助 / エラー背景", ColorTextMuted, ColorErrorBg},
	}
	for _, p := range pairs {
		if got := contrast(p.fg, p.bg); got < 4.5 {
			t.Errorf("%s: コントラスト %.2f < 4.5", p.name, got)
		}
	}
}

func (h *harness) click(t *testing.T, label string) {
	t.Helper()
	if err := h.tt.Click(label); err != nil {
		t.Fatal(err)
	}
}

// answer は選択ダイアログの答えを返し、呼ばれたことを asked で知らせる。
func (h *harness) answer(v *string) (string, bool) {
	h.mu.Lock()
	path := *v
	h.mu.Unlock()
	h.asked <- struct{}{}
	return path, path != ""
}

func (h *harness) set(images, audio string) {
	h.mu.Lock()
	h.images, h.audio = images, audio
	h.mu.Unlock()
}

// inEditor は編集画面（設定パネル）が出ているかを返す。
func (h *harness) inEditor() bool {
	_, ok := h.tt.Find("settings-panel")
	return ok
}

// fakeTransport は時刻をテストから操れる偽の再生。Position は pos、Playing は playing を返す。
type fakeTransport struct {
	mu      sync.Mutex
	pos     time.Duration
	playing bool
	plays   int
	closed  bool
}

func (f *fakeTransport) Play()  { f.mu.Lock(); f.playing = true; f.plays++; f.mu.Unlock() }
func (f *fakeTransport) Pause() { f.mu.Lock(); f.playing = false; f.mu.Unlock() }
func (f *fakeTransport) Seek(t time.Duration) {
	f.mu.Lock()
	f.pos = t
	f.mu.Unlock()
}
func (f *fakeTransport) Position() time.Duration { f.mu.Lock(); defer f.mu.Unlock(); return f.pos }
func (f *fakeTransport) Playing() bool           { f.mu.Lock(); defer f.mu.Unlock(); return f.playing }
func (f *fakeTransport) Close()                  { f.mu.Lock(); f.closed = true; f.mu.Unlock() }

// setPos は再生位置を進める（再生中の音声が進んだことを表す）。
func (f *fakeTransport) setPos(t time.Duration) { f.mu.Lock(); f.pos = t; f.mu.Unlock() }

// stop は曲の終わりまで再生し終えたことを表す。
func (f *fakeTransport) stop() { f.mu.Lock(); f.playing = false; f.mu.Unlock() }

func (h *harness) inEditorTester(tt *ui.Tester) bool {
	_, ok := tt.Find("settings-panel")
	return ok
}

// benchMaterials はベンチマーク用の素材のパス（画像 1 枚のフォルダと音楽ファイル）を作る。
func benchMaterials(b *testing.B) (dir, audio string) {
	b.Helper()
	root := b.TempDir()
	dir = filepath.Join(root, "photos")
	if err := os.Mkdir(dir, 0o700); err != nil {
		b.Fatal(err)
	}
	audio = filepath.Join(root, "song.mp3")
	if err := os.WriteFile(audio, nil, 0o600); err != nil {
		b.Fatal(err)
	}
	return dir, audio
}

type mediaAudio = media.Audio

// fakeExport は偽の書き出しセッション。書き込まれたフレーム数を数え、release が閉じるまで 1 フレームごとに待てる。
type fakeExport struct {
	mu       sync.Mutex
	frames   int
	finished bool
	aborted  int
	gate     chan struct{} // nil でなければ、WriteFrame のたびにここから 1 つ受け取るまで待つ
	opts     export.Options
	failWith error
}

func (f *fakeExport) WriteFrame(pix []byte) error {
	if f.gate != nil {
		if _, ok := <-f.gate; !ok {
			return errors.New("中止")
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.aborted > 0 {
		return errors.New("中止")
	}
	if len(pix) != f.opts.Width*f.opts.Height*4 {
		return errors.New("フレームの大きさが違う")
	}
	f.frames++
	return f.failWith
}

func (f *fakeExport) Finish() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.finished = true
	return nil
}

func (f *fakeExport) Abort() {
	f.mu.Lock()
	f.aborted++
	gate := f.gate
	f.mu.Unlock()
	if gate != nil {
		defer func() { _ = recover() }() // すでに閉じていてもよい
		close(gate)
	}
}

func (f *fakeExport) written() int { f.mu.Lock(); defer f.mu.Unlock(); return f.frames }

func (h *harness) startExport(o export.Options) (ExportSession, error) {
	if h.exportErr != nil {
		return nil, h.exportErr
	}
	h.exp.opts = o
	return h.exp, nil
}
