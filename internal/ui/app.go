// Package ui は MyGo の画面を提供する。MyGo に依存するのはこのパッケージだけにする（ADR 0002）。
package ui

import (
	"log"
	"os"
	"path/filepath"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/o-ga09/mad-maker/internal/editor"
	"github.com/o-ga09/mad-maker/internal/media"
)

// Config は画面の外から差し込むもの。nil のものは既定の動作になる。テストでは差し替える。
type Config struct {
	// Init は起動時の指定（コマンドライン引数）。画像フォルダと音楽ファイルが揃っていれば素材待ちを出さず読み込み中から始める。
	Init editor.StateInit
	// Modal はダイアログ表示中に true を返す。このとき Esc ではアプリを終了しない（9.1.1）。
	Modal func() bool
	// Quit は終了の要求。既定は mygo.App.Quit。
	Quit func()
	// PickImagesDir は画像フォルダの選択ダイアログを開く。選ばなかったとき ok は false。既定は mygo.Dialog.Open。
	PickImagesDir func() (path string, ok bool)
	// PickAudioFile は音楽ファイルの選択ダイアログを開く。選ばなかったとき ok は false。既定は mygo.Dialog.Open。
	PickAudioFile func() (path string, ok bool)
	// CountImages はフォルダの画像の枚数を返す。既定は media.ListImages の件数。
	CountImages func(dir string) (int, error)
	// OnLoad は素材が揃って読み込みを始めるときに呼ばれる。読み込みの実装は後続の Issue。
	OnLoad func(imagesDir, audioPath string)
}

func (c *Config) fillDefaults() {
	if c.Quit == nil {
		c.Quit = mygo.App.Quit
	}
	if c.PickImagesDir == nil {
		c.PickImagesDir = func() (string, bool) {
			return pick(mygo.OpenDialogOptions{Title: imagesCardTitle, Directory: true})
		}
	}
	if c.PickAudioFile == nil {
		c.PickAudioFile = func() (string, bool) {
			return pick(mygo.OpenDialogOptions{
				Title:   audioCardTitle,
				Filters: []mygo.FileFilter{{Name: "音楽", Extensions: []string{"mp3", "wav"}}},
			})
		}
	}
	if c.CountImages == nil {
		c.CountImages = func(dir string) (int, error) {
			paths, err := media.ListImages(dir)
			return len(paths), err
		}
	}
}

// pick は選択ダイアログを開き、選ばれたパスを返す。キャンセルとエラーは ok=false（状態は変えない）。
func pick(opts mygo.OpenDialogOptions) (string, bool) {
	paths, err := mygo.Dialog.Open(opts)
	if err != nil {
		log.Printf("選択ダイアログを開けません: %v", err)
		return "", false
	}
	if len(paths) == 0 {
		return "", false
	}
	return paths[0], true
}

// model は画面の状態。editor.State の変更を signal で画面に伝える。
type model struct {
	cfg   Config
	ctx   *ui.Context
	state editor.State
	rev   *ui.Signal[int] // state が変わるたびに増やす
}

func (m *model) changed() { m.rev.Update(func(n int) int { return n + 1 }) }

// drop はドロップされたパスを種類に分けて状態機械へ渡す。
func (m *model) drop(paths []string) {
	items := make([]editor.DropItem, 0, len(paths))
	for _, p := range paths {
		info, err := os.Stat(p)
		isDir := err == nil && info.IsDir()
		items = append(items, editor.DropItem{Kind: editor.ClassifyDrop(p, isDir), Path: p})
	}
	m.apply(items...)
}

func (m *model) apply(items ...editor.DropItem) {
	start := m.state.Drop(items...)
	m.changed()
	if start && m.cfg.OnLoad != nil {
		m.cfg.OnLoad(m.state.ImagesDir(), m.state.AudioPath())
	}
}

// pickImages・pickAudio はカードのクリックで選択ダイアログを開く。ダイアログは別 goroutine で開き、結果を画面のスレッドへ戻す。
func (m *model) pickImages() { m.pickWith(m.cfg.PickImagesDir, editor.DropImages) }
func (m *model) pickAudio()  { m.pickWith(m.cfg.PickAudioFile, editor.DropAudio) }

func (m *model) pickWith(pick func() (string, bool), kind editor.DropKind) {
	if m.state.Phase() != editor.PhaseWaiting {
		return
	}
	go func() {
		path, ok := pick()
		if !ok {
			return
		}
		m.ctx.Post(func() { m.apply(editor.DropItem{Kind: kind, Path: path}) })
	}()
}

// material はヘッダーの素材名。音楽ファイルの名前（なければ画像フォルダの名前）。
func (m *model) material() string {
	m.rev.Get()
	switch {
	case m.state.AudioPath() != "":
		return filepath.Base(m.state.AudioPath())
	case m.state.ImagesDir() != "":
		return filepath.Base(m.state.ImagesDir())
	}
	return ""
}

var pageStyle = s.Of(
	s.Width(s.Fill), s.Height(s.Fill),
	s.Background(ColorBackground), s.TextColor(ColorText),
	s.FontSize(FontSizeBody), s.Font(FontFamily),
)

// Root はウィンドウの内容を作る。ヘッダーの下に、状態に応じた画面が入る。
func Root(cfg Config) func() {
	cfg.fillDefaults()
	return func() {
		m := &model{cfg: cfg, ctx: ui.Current(), state: editor.NewState(cfg.Init), rev: ui.NewSignal(0)}
		ui.Shortcut(0, ui.KeyEscape, func() {
			if cfg.Modal != nil && cfg.Modal() {
				return
			}
			cfg.Quit()
		})
		ui.Column().Style(pageStyle).OnFileDrop(m.drop).Children(func() {
			Header(HeaderOptions{Material: m.material})
			ui.Dynamic(func() {
				m.rev.Get()
				switch m.state.Phase() {
				case editor.PhaseWaiting:
					m.waitingScreen()
				default:
					m.loadingScreen()
				}
			})
		})
		if m.state.Phase() == editor.PhaseLoading && cfg.OnLoad != nil {
			cfg.OnLoad(m.state.ImagesDir(), m.state.AudioPath())
		}
	}
}

// Run はウィンドウを開き、閉じるまで戻らない。
func Run(cfg Config) error {
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
			Title:     WindowTitle,
			Width:     WindowWidth,
			Height:    WindowHeight,
			MinWidth:  WindowMinWidth,
			MinHeight: WindowMinHeight,
			Content:   ui.View(Root(cfg)),
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Printf("mygo: %v", err)
		return err
	}
	return nil
}
