package ui

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/ui"

	"github.com/o-ga09/mad-maker/internal/editor"
)

// loader は動きを test から操る偽の読み込み。呼ばれるたびに started へ 1 つ送り、gate が閉じる（または ctx が終わる）まで待つ。
type loader struct {
	wg      sync.WaitGroup
	started chan int // 何回目の呼び出しか
	mu      sync.Mutex
	calls   int
	// run は 1 回の呼び出しの中身。n は 1 から数えた呼び出しの回数。
	run func(ctx context.Context, n int, report func(Progress)) (*Material, error)
}

func newLoader(run func(ctx context.Context, n int, report func(Progress)) (*Material, error)) *loader {
	return &loader{started: make(chan int, 16), run: run}
}

func (l *loader) Load(ctx context.Context, _, _ string, report func(Progress)) (*Material, error) {
	l.wg.Add(1)
	defer l.wg.Done()
	l.mu.Lock()
	l.calls++
	n := l.calls
	l.mu.Unlock()
	l.started <- n
	return l.run(ctx, n, report)
}

func (l *loader) count() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.calls
}

// finished は読み込みの goroutine がすべて戻る（リークしない）ことを確かめる。
func (l *loader) finished(t *testing.T) {
	t.Helper()
	done := make(chan struct{})
	go func() { l.wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("読み込みの goroutine が戻らない（リーク）")
	}
}

func detected() *Material {
	return editorMaterial(2, editor.DetectResult{Detected: true, BPM: 120})
}

func startedWith(t *testing.T, l *loader) {
	t.Helper()
	select {
	case <-l.started:
	case <-time.After(5 * time.Second):
		t.Fatal("読み込みが始まらない")
	}
}

func TestLoadingProgress(t *testing.T) {
	dir, audioPath := materials(t, 5)
	step := make(chan struct{})
	l := newLoader(func(_ context.Context, _ int, report func(Progress)) (*Material, error) {
		report(Progress{Stage: StageImages, Done: 2, Total: 5})
		<-step
		report(Progress{Stage: StageAnalysis, Done: 5, Total: 5, AudioDuration: 3*time.Minute + 25*time.Second})
		<-step
		return detected(), nil
	})
	h := newHarnessWith(editor.StateInit{ImagesDir: dir, AudioPath: audioPath}, func(c *Config) { c.Load = l.Load })
	startedWith(t, l)
	waitFor(t, h, func() bool { return h.tt.HasText("画像のデコード（2 / 5）") })
	for label, want := range map[string]string{"stage-images-state": stageRunning, "stage-audio-state": stagePending, "stage-analysis-state": stagePending} {
		if !h.tt.HasExactText(want) {
			t.Errorf("%s: %q がない: %q", label, want, h.tt.Texts())
		}
	}
	if _, ok := h.tt.Find("stage-images-spinner"); !ok {
		t.Error("進行中の段階にスピナーがない")
	}
	if _, ok := h.tt.Find("images-progress"); !ok {
		t.Error("画像の枚数の進捗バーがない")
	}

	step <- struct{}{}
	waitFor(t, h, func() bool { return h.tt.HasText("音楽のデコード（3:25）") })
	if !h.tt.HasExactText(stageDone) || !h.tt.HasText("画像のデコード（5 / 5）") {
		t.Errorf("完了の表示: %q", h.tt.Texts())
	}
	if _, ok := h.tt.Find("stage-analysis-spinner"); !ok {
		t.Error("解析中にスピナーがない")
	}

	step <- struct{}{}
	waitFor(t, h, func() bool { return h.inEditor() })
	if h.tt.HasText(detectFailedNote) {
		t.Error("検出できたのに手動指定の案内が出ている")
	}
	l.finished(t)
}

func TestLoadErrors(t *testing.T) {
	dir, audioPath := materials(t, 1)
	tests := []struct {
		name   string
		err    error
		cause  string
		detail string
	}{
		{"画像が 0 枚", &LoadError{Kind: editor.ProblemNoImages, Err: errors.New("フォルダ「empty」に画像がありません")},
			ProblemText(editor.Problem{Kind: editor.ProblemNoImages}), "フォルダ「empty」に画像がありません"},
		{"壊れたファイル", &LoadError{Kind: editor.ProblemLoadFailed, Err: errors.New("画像「broken.png」を読み込めません（壊れている可能性があります）")},
			ProblemText(editor.Problem{Kind: editor.ProblemLoadFailed}), "broken.png"},
		{"種類のわからないエラーも読み込みの失敗", errors.New("boom"),
			ProblemText(editor.Problem{Kind: editor.ProblemLoadFailed}), "boom"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := newLoader(func(context.Context, int, func(Progress)) (*Material, error) { return nil, tt.err })
			h := newHarnessWith(editor.StateInit{ImagesDir: dir, AudioPath: audioPath}, func(c *Config) { c.Load = l.Load })
			waitFor(t, h, func() bool { return h.tt.HasText(errorTitle) })
			for _, want := range []string{tt.cause, tt.detail, errorNextStep, errorStays} {
				if !h.tt.HasText(want) {
					t.Errorf("エラーの画面に %q がない: %q", want, h.tt.Texts())
				}
			}
			if h.quits != 0 {
				t.Error("エラーでアプリを終了してはいけない")
			}
			card, ok := h.tt.Find("error-card")
			if !ok {
				t.Fatal("エラーのカードがない")
			}
			if got, want := h.tt.Image().RGBAAt(int(card.X+card.W/2), int(card.Y)), fromStyle(ColorError); got != want {
				t.Errorf("エラーのカードの枠 = %v, want %v（赤）", got, want)
			}
			l.finished(t)
		})
	}
}

func TestDetectFailedGoesToPreview(t *testing.T) {
	dir, audioPath := materials(t, 1)
	l := newLoader(func(context.Context, int, func(Progress)) (*Material, error) {
		return editorMaterial(2, editor.DetectResult{Err: "拍を検出できませんでした"}), nil
	})
	h := newHarnessWith(editor.StateInit{ImagesDir: dir, AudioPath: audioPath}, func(c *Config) { c.Load = l.Load })
	waitFor(t, h, func() bool { return h.inEditor() })
	if h.tt.HasText(errorTitle) {
		t.Error("BPM を検出できなくてもエラーにはしない")
	}
	if !h.tt.HasText(detectFailedNote) || !h.tt.HasText("拍を検出できませんでした") {
		t.Errorf("手動指定への切り替えと理由が出ていない: %q", h.tt.Texts())
	}
}

func TestRedropAfterError(t *testing.T) {
	dir, audioPath := materials(t, 1)
	l := newLoader(func(_ context.Context, n int, _ func(Progress)) (*Material, error) {
		if n == 1 {
			return nil, &LoadError{Kind: editor.ProblemLoadFailed, Err: errors.New("壊れています")}
		}
		return detected(), nil
	})
	h := newHarnessWith(editor.StateInit{ImagesDir: dir, AudioPath: audioPath}, func(c *Config) { c.Load = l.Load })
	waitFor(t, h, func() bool { return h.tt.HasText(errorTitle) })

	h.tt.DropFiles(ui.Point{X: 600, Y: 400}, dir)
	waitFor(t, h, func() bool { return h.inEditor() })
	if l.count() != 2 || len(h.loads) != 2 {
		t.Errorf("ドロップし直したらもう一度読み込む: loads=%d OnLoad=%d", l.count(), len(h.loads))
	}
	l.finished(t)
}

func TestStaleLoadIsDiscarded(t *testing.T) {
	dir, audioPath := materials(t, 1)
	gateA, gateB := make(chan struct{}), make(chan struct{})
	l := newLoader(func(_ context.Context, n int, _ func(Progress)) (*Material, error) {
		if n == 1 {
			<-gateA // 中止されても結果を返してしまう読み込み
			return detected(), nil
		}
		<-gateB
		return nil, &LoadError{Kind: editor.ProblemLoadFailed, Err: errors.New("B が失敗")}
	})
	h := newHarnessWith(editor.StateInit{ImagesDir: dir, AudioPath: audioPath}, func(c *Config) { c.Load = l.Load })
	startedWith(t, l)

	h.m.startLoad() // 素材をドロップし直した場合と同じ：新しい読み込みが前のものを置き換える
	startedWith(t, l)

	close(gateA) // 古い読み込み A が成功で戻る
	for i := 0; i < 50; i++ {
		h.tt.Frame()
		time.Sleep(time.Millisecond)
	}
	if h.inEditor() || !h.tt.HasText(loadingText) {
		t.Fatalf("古い読み込みの結果を捨てていない: %q", h.tt.Texts())
	}
	close(gateB)
	waitFor(t, h, func() bool { return h.tt.HasText(errorTitle) })
	if !h.tt.HasText("B が失敗") {
		t.Errorf("新しい読み込みの結果が出ていない: %q", h.tt.Texts())
	}
	l.finished(t)
}

func TestCloseCancelsLoading(t *testing.T) {
	dir, audioPath := materials(t, 1)
	l := newLoader(func(ctx context.Context, _ int, _ func(Progress)) (*Material, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	})
	h := newHarnessWith(editor.StateInit{ImagesDir: dir, AudioPath: audioPath}, func(c *Config) { c.Load = l.Load })
	startedWith(t, l)
	h.m.close()
	l.finished(t) // 閉じたら goroutine が戻る
}

func TestRootRebuildKeepsState(t *testing.T) {
	dir, audioPath := materials(t, 1)
	l := newLoader(func(ctx context.Context, _ int, _ func(Progress)) (*Material, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	})
	counts := 0
	cfg := Config{Init: editor.StateInit{ImagesDir: dir, AudioPath: audioPath}, Load: l.Load, Quit: func() {},
		CountImages: func(string) (int, error) { counts++; return 1, nil },
		OnLoad:      func(string, string) {}}
	view, m := newRoot(cfg)
	ui.NewTester(view, WindowWidth, WindowHeight)
	ui.NewTester(view, WindowWidth, WindowHeight) // ビルダーの再実行
	startedWith(t, l)
	m.close()
	l.finished(t)
	if l.count() != 1 {
		t.Errorf("ビルダーを再実行しても読み込みは 1 回だけ: %d", l.count())
	}
	if counts != 1 {
		t.Errorf("枚数を数えるのは 1 回だけ: %d", counts)
	}
}

func TestCountImagesOnlyOnDrop(t *testing.T) {
	dir, audioPath := materials(t, 3)
	counts := 0
	h := newHarnessWith(editor.StateInit{}, func(c *Config) {
		c.CountImages = func(string) (int, error) { counts++; return 3, nil }
	})
	h.tt.DropFiles(ui.Point{X: 600, Y: 400}, dir)
	for i := 0; i < 5; i++ {
		h.tt.Frame()
	}
	h.tt.DropFiles(ui.Point{X: 600, Y: 400}, audioPath) // 音楽のドロップでは数え直さない
	if counts != 1 {
		t.Errorf("CountImages の呼び出し = %d, want 1", counts)
	}
}

// --- DefaultLoad（実際のファイル） ---

func writePNG(t *testing.T, path string) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	img.Set(1, 1, color.RGBA{200, 0, 0, 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
}

func writeWAV(t *testing.T, path string, seconds int, click bool, bpm float64) {
	t.Helper()
	const rate = 22050
	samples := make([]float32, rate*seconds)
	if click {
		period := int(60 / bpm * rate)
		for i := 0; i < len(samples); i += period {
			for j := 0; j < 400 && i+j < len(samples); j++ {
				samples[i+j] = 0.9 * float32(1-float64(j)/400) * float32((j/10)%2*2-1)
			}
		}
	}
	var buf bytes.Buffer
	if err := audio.NewSound(rate, 1, samples).WriteWAV(&buf); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestDefaultLoad(t *testing.T) {
	noop := func(Progress) {}
	t.Run("成功：進捗は段階の順に進み、枚数が実際の値", func(t *testing.T) {
		root := t.TempDir()
		for _, n := range []string{"1.png", "2.png", "3.png"} {
			writePNG(t, filepath.Join(root, n))
		}
		wav := filepath.Join(t.TempDir(), "a.wav")
		writeWAV(t, wav, 10, true, 120)
		var got []Progress
		mat, err := DefaultLoad(context.Background(), root, wav, func(p Progress) { got = append(got, p) })
		if err != nil {
			t.Fatal(err)
		}
		if len(mat.Images) != 3 || !mat.Detect.Detected || mat.Detect.BPM < 119 || mat.Detect.BPM > 121 {
			t.Errorf("images=%d detect=%+v", len(mat.Images), mat.Detect)
		}
		if len(mat.Thumbs) != 3 || mat.Thumbs[0].Rect.Dx() > ThumbSize || mat.Thumbs[0].Rect.Dy() > ThumbSize {
			t.Errorf("サムネイルは読み込み時に縮小して作る: %d 枚、%v", len(mat.Thumbs), mat.Thumbs[0].Rect)
		}
		prev := StageImages
		for _, p := range got {
			if p.Stage < prev || p.Done > p.Total {
				t.Fatalf("進捗が戻る・超える: %+v", got)
			}
			prev = p.Stage
		}
		last := got[len(got)-1]
		if last.Stage != StageAnalysis || last.Done != 3 || last.AudioDuration < 9*time.Second {
			t.Errorf("最後の進捗 = %+v", last)
		}
	})
	t.Run("画像が 0 枚", func(t *testing.T) {
		_, err := DefaultLoad(context.Background(), t.TempDir(), "x.wav", noop)
		var le *LoadError
		if !errors.As(err, &le) || le.Kind != editor.ProblemNoImages {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("壊れた画像はファイル名つき", func(t *testing.T) {
		root := t.TempDir()
		if err := os.WriteFile(filepath.Join(root, "broken.png"), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		_, err := DefaultLoad(context.Background(), root, "x.wav", noop)
		var le *LoadError
		if !errors.As(err, &le) || le.Kind != editor.ProblemLoadFailed || !contains(err.Error(), "broken.png") {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("壊れた音楽はファイル名つき", func(t *testing.T) {
		root := t.TempDir()
		writePNG(t, filepath.Join(root, "1.png"))
		bad := filepath.Join(t.TempDir(), "bad.wav")
		if err := os.WriteFile(bad, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		_, err := DefaultLoad(context.Background(), root, bad, noop)
		var le *LoadError
		if !errors.As(err, &le) || le.Kind != editor.ProblemLoadFailed || !contains(err.Error(), "bad.wav") {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("拍がなくてもエラーにしない", func(t *testing.T) {
		root := t.TempDir()
		writePNG(t, filepath.Join(root, "1.png"))
		wav := filepath.Join(t.TempDir(), "silence.wav")
		writeWAV(t, wav, 5, false, 0)
		mat, err := DefaultLoad(context.Background(), root, wav, noop)
		if err != nil {
			t.Fatal(err)
		}
		if mat.Detect.Detected || mat.Detect.Err == "" {
			t.Errorf("detect = %+v", mat.Detect)
		}
	})
	t.Run("中止されたら戻る", func(t *testing.T) {
		root := t.TempDir()
		writePNG(t, filepath.Join(root, "1.png"))
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if _, err := DefaultLoad(ctx, root, "x.wav", noop); !errors.Is(err, context.Canceled) {
			t.Errorf("err = %v", err)
		}
	})
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
