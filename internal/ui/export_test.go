package ui

import (
	"context"
	"errors"
	"image"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/o-ga09/mad-maker/internal/editor"
	"github.com/o-ga09/mad-maker/internal/export"
	"github.com/o-ga09/mad-maker/internal/media"
)

// exportMaterial は書き出しのテスト用：色の違う 4 枚の画像と、samples サンプル（44100Hz）の音楽。
// 1280×720 の描画は -race では遅いので、最後まで書き出すテストは短く（0.2 秒 = 6 フレーム）、1 フレームずつ進めるテストは 1 秒（30 フレーム）にする。
func exportMaterial(samples int) *Material {
	m := previewMaterial()
	m.Audio = &media.Audio{Samples: make([]float32, samples), Channels: 1, SampleRate: 44100}
	return m
}

// newExportEditorWith は編集画面が出ていて、書き出しの偽物を使うハーネスを返す。destExists は保存先に同名のファイルがあるか、
// gate は偽の書き出しを 1 フレームずつ進めるためのチャンネル（nil なら止まらない）。
func newExportEditorWith(t *testing.T, destExists bool, gate chan struct{}, mod func(*Config)) *harness {
	t.Helper()
	dir, audio := materials(t, 1)
	l := newLoader(func(context.Context, int, func(Progress)) (*Material, error) {
		return exportMaterial(map[bool]int{true: 44100, false: 8820}[gate != nil]), nil
	})
	h := &harness{asked: make(chan struct{}, 8), tr: &fakeTransport{}, exp: &fakeExport{gate: gate}, destExists: destExists}
	cfg := Config{
		Init: editor.StateInit{ImagesDir: dir, AudioPath: audio}, Quit: func() { h.quits++ }, Load: l.Load,
		CountImages:  func(string) (int, error) { return 1, nil },
		NewTransport: func(*media.Audio) Transport { return h.tr },
		FindFFmpeg:   func() (string, error) { return "ffmpeg", nil },
		StartExport:  func(o export.Options) (ExportSession, error) { return h.startExport(o) },
		FileExists:   func(string) (bool, error) { return h.destExists, nil },
		OnLoad:       func(i, a string) { h.loads = append(h.loads, [2]string{i, a}) },
	}
	if mod != nil {
		mod(&cfg)
	}
	view, m := newRoot(cfg)
	h.m = m
	h.tt = ui.NewTester(view, WindowWidth, WindowHeight)
	h.tt.Frame()
	waitFor(t, h, h.inEditor)
	return h
}

func (h *harness) has(label string) bool { _, ok := h.tt.Find(label); return ok }

func TestExportConfirmDialog(t *testing.T) {
	h := newExportEditorWith(t, true, nil, nil)
	h.click(t, playLabel) // 再生中に書き出しを始めると、音は止まる
	h.click(t, exportButton)
	if !h.has("confirm-dialog") {
		t.Fatalf("同名のファイルがあれば上書き確認を出す: %q", h.tt.Texts())
	}
	for _, want := range []string{confirmTitle, "song_mad.mp4", confirmLossNote, confirmKeys, "⚠", confirmCancel, confirmOverwrite} {
		if !h.tt.HasText(want) {
			t.Errorf("上書き確認に %q がない: %q", want, h.tt.Texts())
		}
	}
	if h.tr.Playing() {
		t.Error("書き出しを始めたら再生を止める")
	}
	if h.exp.written() != 0 || h.exp.opts.OutPath != "" {
		t.Error("確認の前に書き出しを始めてはいけない")
	}
	// 背景を暗くする：ダイアログの外の画素が暗い。
	ov, _ := h.tt.Find("export-overlay")
	if got := h.tt.Image().RGBAAt(int(ov.X)+4, int(ov.Y)+int(ov.H)-4); got.R > 15 || got.G > 15 {
		t.Errorf("背景が暗くなっていない: %v", got)
	}
}

func TestExportConfirmAnswers(t *testing.T) {
	t.Run("N でキャンセル", func(t *testing.T) {
		h := newExportEditorWith(t, true, nil, nil)
		h.tt.Key(0, ui.KeyE)
		h.tt.Key(0, ui.KeyN)
		h.tt.Frame()
		if h.has("confirm-dialog") || h.exp.written() != 0 || h.m.flow.Active() {
			t.Errorf("N でプレビューへ戻る: %q", h.tt.Texts())
		}
	})
	t.Run("Esc でキャンセル。アプリは終了しない", func(t *testing.T) {
		h := newExportEditorWith(t, true, nil, nil)
		h.tt.Key(0, ui.KeyE)
		h.tt.Key(0, ui.KeyEscape)
		h.tt.Frame()
		if h.has("confirm-dialog") || h.quits != 0 {
			t.Errorf("ダイアログ表示中の Esc は終了しない: dialog=%v quits=%d", h.has("confirm-dialog"), h.quits)
		}
		h.tt.Key(0, ui.KeyEscape) // ダイアログがなければ終了
		if h.quits != 1 {
			t.Errorf("ダイアログがないときの Esc は終了: %d", h.quits)
		}
	})
	t.Run("キャンセルボタン", func(t *testing.T) {
		h := newExportEditorWith(t, true, nil, nil)
		h.tt.Key(0, ui.KeyE)
		h.click(t, confirmCancel)
		h.tt.Frame()
		if h.has("confirm-dialog") || h.exp.written() != 0 {
			t.Error("キャンセルボタン")
		}
	})
	for name, key := range map[string]ui.Key{"Y で上書き": ui.KeyY, "Enter で上書き": ui.KeyEnter} {
		t.Run(name, func(t *testing.T) {
			h := newExportEditorWith(t, true, nil, nil)
			h.tt.Key(0, ui.KeyE)
			h.tt.Key(0, key)
			waitFor(t, h, func() bool { return h.has("result-dialog") })
			if h.exp.written() != exportFrames || !h.exp.finished {
				t.Errorf("書き出し: frames=%d finished=%v", h.exp.written(), h.exp.finished)
			}
			if !h.tt.HasText(resultOKTitle) {
				t.Errorf("完了の表示: %q", h.tt.Texts())
			}
		})
	}
	t.Run("上書きして書き出すボタン", func(t *testing.T) {
		h := newExportEditorWith(t, true, nil, nil)
		h.tt.Key(0, ui.KeyE)
		h.click(t, confirmOverwrite)
		waitFor(t, h, func() bool { return h.has("result-dialog") })
		if h.exp.written() != exportFrames {
			t.Errorf("frames = %d", h.exp.written())
		}
	})
}

func TestExportWithoutExistingFileStartsAtOnce(t *testing.T) {
	gate := make(chan struct{})
	h := newExportEditorWith(t, false, gate, nil)
	h.click(t, exportButton)
	if h.has("confirm-dialog") || !h.has("progress-dialog") {
		t.Fatalf("同名のファイルがなければ確認なしで始める: %q", h.tt.Texts())
	}
	h.tt.Key(0, ui.KeyEscape) // 後始末
	h.tt.Frame()
}

// exportFrames は 0.2 秒・30fps の書き出しのフレーム数。
const exportFrames = 6

var progressRe = regexp.MustCompile(`^\d+ / 30 フレーム（\d+%）$`)

func TestExportProgressAndCancel(t *testing.T) {
	gate := make(chan struct{})
	h := newExportEditorWith(t, false, gate, nil)
	h.tt.Key(0, ui.KeyE)
	job := h.m.job
	if job == nil {
		t.Fatal("書き出しが始まらない")
	}
	for i := 0; i < 6; i++ {
		gate <- struct{}{}
	}
	waitFor(t, h, func() bool {
		for _, s := range h.tt.Texts() {
			if progressRe.MatchString(s) {
				return true
			}
		}
		return false
	})
	for _, want := range []string{exportTitle, "mp4（H.264 + AAC）", "1280×720", "30 fps", exportCancelNote, confirmCancel} {
		if !h.tt.HasText(want) {
			t.Errorf("書き出し中の表示に %q がない: %q", want, h.tt.Texts())
		}
	}
	if !h.tt.HasText("song_mad.mp4") || !h.has("progress-bar") {
		t.Errorf("保存先と進捗バー: %q", h.tt.Texts())
	}
	// キャンセル：ffmpeg を止め（途中のファイルを削除し）、goroutine が戻る。
	h.click(t, confirmCancel)
	h.tt.Frame()
	select {
	case <-job.done:
	case <-time.After(5 * time.Second):
		t.Fatal("キャンセルしても書き出しの goroutine が戻らない（リーク）")
	}
	if h.exp.aborted != 1 || h.exp.finished {
		t.Errorf("Abort の回数 = %d, finished = %v", h.exp.aborted, h.exp.finished)
	}
	if h.has("progress-dialog") || h.has("result-dialog") || h.m.job != nil || h.m.flow.Active() {
		t.Errorf("キャンセルしたら画面に戻る（結果は出さない）: %q", h.tt.Texts())
	}
	// 書き出しが終わったので、再生は使える。
	h.click(t, "preview-stage")
	h.tt.Key(0, ui.KeySpace)
	if !h.tr.Playing() {
		t.Error("キャンセルしたあとは再生できる")
	}
}

func TestExportEscCancelsRunning(t *testing.T) {
	gate := make(chan struct{})
	h := newExportEditorWith(t, false, gate, nil)
	h.tt.Key(0, ui.KeyE)
	job := h.m.job
	h.tt.Key(0, ui.KeyEscape)
	select {
	case <-job.done:
	case <-time.After(5 * time.Second):
		t.Fatal("goroutine が戻らない")
	}
	if h.quits != 0 || h.exp.aborted != 1 {
		t.Errorf("書き出し中の Esc はキャンセル（終了しない）: quits=%d aborted=%d", h.quits, h.exp.aborted)
	}
}

func TestExportBlocksPlaybackAndSettings(t *testing.T) {
	gate := make(chan struct{})
	h := newExportEditorWith(t, false, gate, nil)
	h.tt.Key(0, ui.KeyE)
	bpm := func() float64 { b, _ := h.m.state.Params(); return b }
	before, plays := bpm(), h.tr.plays
	h.tt.Key(0, ui.KeySpace)
	h.tt.Key(0, ui.KeyRight)
	h.tt.Key(0, ui.KeyUp)
	h.tt.Key(0, ui.KeyB)
	h.tt.Key(0, ui.KeyS)
	if h.tr.plays != plays || h.tr.Position() != 0 || bpm() != before || h.m.state.Mode() != editor.BPMAuto || h.m.state.BeatsPerSwitch() != 1 {
		t.Errorf("書き出し中は再生と設定を止める: plays=%d pos=%v bpm=%v mode=%v", h.tr.plays, h.tr.Position(), bpm(), h.m.state.Mode())
	}
	other, _ := materials(t, 1)
	h.tt.DropFiles(ui.Point{X: 100, Y: 300}, other)
	if len(h.loads) != 1 {
		t.Error("書き出し中は素材を入れ替えない")
	}
	h.tt.Key(0, ui.KeyEscape)
	h.tt.Frame()
	h.tt.Key(0, ui.KeyUp)
	if bpm() != before+1 && h.m.state.Mode() == editor.BPMManual {
		t.Logf("キャンセル後の設定: %v", bpm())
	}
}

func TestExportFailures(t *testing.T) {
	t.Run("ffmpeg が無い：インストール方法がわかる", func(t *testing.T) {
		h := newExportEditorWith(t, false, nil, func(c *Config) {
			c.FindFFmpeg = func() (string, error) { return "", export.ErrFFmpegNotFound }
		})
		h.click(t, exportButton)
		if !h.has("result-dialog") || !h.tt.HasText(resultFailTitle) {
			t.Fatalf("ffmpeg が無いとき: %q", h.tt.Texts())
		}
		for _, want := range []string{"brew install ffmpeg", "apt install ffmpeg", "winget install ffmpeg"} {
			found := false
			for _, s := range h.tt.Texts() {
				if len(s) > 0 && containsStr(s, want) {
					found = true
				}
			}
			if !found {
				t.Errorf("インストール方法 %q が出ていない", want)
			}
		}
		if h.m.flow.Active() {
			t.Error("書き出しの状態は待機のまま")
		}
		h.click(t, resultClose)
		h.tt.Frame()
		if h.has("result-dialog") {
			t.Error("閉じるで消える")
		}
	})
	t.Run("ffmpeg を起動できない", func(t *testing.T) {
		h := newExportEditorWith(t, false, nil, nil)
		h.exportErr = errors.New("ffmpeg を起動できません: boom")
		h.click(t, exportButton)
		if !h.tt.HasText(resultFailTitle) || !h.tt.HasText("ffmpeg を起動できません: boom") || h.m.flow.Active() {
			t.Errorf("%q", h.tt.Texts())
		}
	})
	t.Run("書き出しの途中で失敗する", func(t *testing.T) {
		h := newExportEditorWith(t, false, nil, nil)
		h.exp.failWith = errors.New("ffmpeg へフレームを渡せません")
		h.click(t, exportButton)
		waitFor(t, h, func() bool { return h.has("result-dialog") })
		if !h.tt.HasText(resultFailTitle) || !h.tt.HasText("ffmpeg へフレームを渡せません") || h.exp.finished {
			t.Errorf("%q", h.tt.Texts())
		}
	})
	t.Run("保存先が音楽ファイルと同じ", func(t *testing.T) {
		var audioPath string
		h := newExportEditorWith(t, false, nil, func(c *Config) { audioPath = c.Init.AudioPath; c.OutPath = audioPath })
		_ = audioPath
		h.click(t, exportButton)
		if !h.tt.HasText(resultFailTitle) || h.exp.written() != 0 {
			t.Errorf("%q", h.tt.Texts())
		}
	})
	t.Run("保存先を確認できない", func(t *testing.T) {
		h := newExportEditorWith(t, false, nil, func(c *Config) {
			c.FileExists = func(string) (bool, error) { return false, errors.New("permission denied") }
		})
		h.click(t, exportButton)
		if !h.tt.HasText(resultFailTitle) || h.exp.written() != 0 {
			t.Errorf("%q", h.tt.Texts())
		}
	})
}

func containsStr(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

func TestExportOutPath(t *testing.T) {
	h := newExportEditorWith(t, true, nil, func(c *Config) { c.OutPath = "/tmp/custom_out.mp4" })
	h.tt.Key(0, ui.KeyE)
	if !h.tt.HasText("custom_out.mp4") {
		t.Errorf("-out の値を保存先にする: %q", h.tt.Texts())
	}
}

// 偽物でなく実際の ffmpeg を呼ぶ。ffmpeg が無い環境ではスキップする（9.3）。
func TestExportWithRealFFmpeg(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg がない")
	}
	root := t.TempDir()
	for _, n := range []string{"1.png", "2.png"} {
		writePNG(t, filepath.Join(root, n))
	}
	wav := filepath.Join(t.TempDir(), "song.wav")
	writeWAV(t, wav, 1, true, 120)
	out := filepath.Join(t.TempDir(), "out.mp4")
	l := newLoader(func(ctx context.Context, _ int, _ func(Progress)) (*Material, error) {
		return DefaultLoad(ctx, root, wav, func(Progress) {})
	})
	cfg := Config{Init: editor.StateInit{ImagesDir: root, AudioPath: wav}, OutPath: out, Quit: func() {}, Load: l.Load,
		NewTransport: func(*media.Audio) Transport { return &fakeTransport{} }}
	view, m := newRoot(cfg)
	h := &harness{tt: ui.NewTester(view, WindowWidth, WindowHeight), m: m, tr: &fakeTransport{}}
	waitFor(t, h, h.inEditor)
	h.tt.Key(0, ui.KeyE)
	waitFor(t, h, func() bool { return h.has("result-dialog") })
	if !h.tt.HasText(resultOKTitle) {
		t.Fatalf("書き出せなかった: %q", h.tt.Texts())
	}
	if info, err := os.Stat(out); err != nil || info.Size() == 0 {
		t.Errorf("mp4 がない: %v", err)
	}
	_ = image.Rect
}

// ウィンドウを閉じたとき（Run の終了時の close）に、書き出し中なら中止して途中のファイルを削除し、goroutine が戻る。
func TestCloseAbortsRunningExport(t *testing.T) {
	gate := make(chan struct{})
	h := newExportEditorWith(t, false, gate, nil)
	h.tt.Key(0, ui.KeyE)
	job := h.m.job
	if job == nil {
		t.Fatal("書き出しが始まらない")
	}
	gate <- struct{}{} // 1 フレーム書き出した途中で閉じる
	h.m.close()
	select {
	case <-job.done:
	case <-time.After(5 * time.Second):
		t.Fatal("ウィンドウを閉じても書き出しの goroutine が戻らない（リーク）")
	}
	if h.exp.aborted != 1 || h.exp.finished || h.m.job != nil {
		t.Errorf("閉じたら中止する: aborted=%d finished=%v job=%v", h.exp.aborted, h.exp.finished, h.m.job)
	}
}
