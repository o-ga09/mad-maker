// Package ui は MyGo の画面を提供する。MyGo に依存するのはこのパッケージだけにする（ADR 0002）。
package ui

import (
	"context"
	"errors"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/o-ga09/mad-maker/internal/editor"
	"github.com/o-ga09/mad-maker/internal/export"
	"github.com/o-ga09/mad-maker/internal/media"
	"github.com/o-ga09/mad-maker/internal/timeline"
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
	// OutPath は書き出し先（-out）。空なら音楽ファイルと同じフォルダの <音楽ファイル名>_mad.mp4（9.1）。
	OutPath string
	// FindFFmpeg・StartExport・FileExists は書き出しの外部との接点。既定は export.FindFFmpeg・export.Start・os.Stat。
	FindFFmpeg  func() (string, error)
	StartExport func(export.Options) (ExportSession, error)
	FileExists  func(path string) (bool, error)
	// NewTransport は音楽の再生を作る。既定は audio.Player。テストでは時刻を差し替えられる偽物を入れる。
	NewTransport func(*media.Audio) Transport
	// Load は素材を読み込んで解析する。既定は DefaultLoad。別 goroutine から呼ばれる。
	Load LoadFunc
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
	if c.FindFFmpeg == nil {
		c.FindFFmpeg = export.FindFFmpeg
	}
	if c.StartExport == nil {
		c.StartExport = func(o export.Options) (ExportSession, error) { return export.Start(o) }
	}
	if c.FileExists == nil {
		c.FileExists = fileExists
	}
	if c.Load == nil {
		c.Load = DefaultLoad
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
// ルートのビルダーが再実行されても状態が消えないよう、ビルダーの外（Root の時点）で作る。
type model struct {
	cfg   Config
	ctx   *ui.Context // 画面のスレッドへ戻すためのもの。ビルダーの実行ごとに差し替わる
	state editor.State
	rev   *ui.Signal[int] // state などが変わるたびに増やす

	started      bool // 起動時の読み込みを始めたか（ビルダーが再実行されても 1 回だけ）
	imageCount   int  // 画像フォルダの画像の枚数。フォルダを受け取ったときに 1 回だけ数える
	imageCountOK bool
	material     *Material                         // 読み込み済みの素材（編集画面が使う）
	thumbs       []*ui.Bitmap                      // 素材パネルのサムネイル。読み込みの完了時に 1 回だけ作る（毎フレームは作らない）
	current      int                               // 表示中の画像の番号（0 始まり）。プレビューの Issue が更新する
	effectOn     [effectKindCount]*ui.Signal[bool] // エフェクトのスイッチ（添字は effect.Kind）。状態機械へ反映する

	tr        Transport // 音楽の再生。読み込みの完了時に 1 回だけ作る
	tl        *timeline.Timeline
	frames    []*ui.Bitmap // 全解像度の画像（Material.Images を使う）。読み込みの完了時に 1 回だけ作る
	pos       *ui.Signal[time.Duration]
	playing   *ui.Signal[bool]
	ended     bool // 曲の終わりまで再生し終えた
	previewEl ui.Element
	cur       editor.Frame // 今の位置の画像とエフェクト（setPos で 1 回だけ計算する）
	curOK     bool

	timelineEl ui.Element

	flow          editor.ExportFlow // 書き出しの状態遷移（D-06）
	job           *exportJob
	exportGen     int    // 今の書き出しの世代。キャンセルした書き出しの結果を捨てるのに使う
	exportDest    string // 保存先
	exportResult  string // 完了・失敗の表示（空なら出さない）
	exportOK      bool
	exportRev     *ui.Signal[int] // ダイアログを作り直す印
	exportDone    *ui.Signal[int] // 書き出したフレーム数
	exportTotal   *ui.Signal[int]
	tlRev         *ui.Signal[int] // タイムラインのクリップ・記号を作り直す印（BPM・間隔・エフェクトの変更）
	clips         []editor.Clip   // タイムラインのクリップの作業用の配列（確保を避けて使い回す）
	progress      Progress
	loadGen       int // 今の読み込みの世代。古い読み込みの結果を捨てるのに使う
	cancelLoading context.CancelFunc
}

func newModel(cfg Config) *model {
	cfg.fillDefaults()
	m := &model{cfg: cfg, state: editor.NewState(cfg.Init), rev: ui.NewSignal(0)}
	for k := range m.effectOn {
		m.effectOn[k] = ui.NewSignal(true)
	}
	m.tlRev = ui.NewSignal(0)
	m.exportRev, m.exportDone, m.exportTotal = ui.NewSignal(0), ui.NewSignal(0), ui.NewSignal(0)
	m.pos, m.playing = ui.NewSignal(time.Duration(0)), ui.NewSignal(false)
	m.countImages()
	return m
}

func (m *model) changed() { m.rev.Update(func(n int) int { return n + 1 }) }

// countImages は今の画像フォルダの画像の枚数を数える。フォルダが変わったときだけ呼ぶ。
func (m *model) countImages() {
	m.imageCount, m.imageCountOK = 0, false
	if dir := m.state.ImagesDir(); dir != "" {
		n, err := m.cfg.CountImages(dir)
		m.imageCount, m.imageCountOK = n, err == nil
	}
}

// begin はビルダーの実行ごとに呼ぶ。画面のスレッドの Context を更新し、起動時に読み込み中なら読み込みを始める（1 回だけ）。
func (m *model) begin(ctx *ui.Context) {
	m.ctx = ctx
	if m.started {
		return
	}
	m.started = true
	// 配色はダークテーマのみ（D-12）。スイッチなどの標準の部品もデザインのライムにする。
	ctx.SetTheme(ui.DarkTheme().WithAccent(ColorAccent))
	if m.state.Phase() == editor.PhaseLoading {
		m.startLoad()
	}
}

// close は読み込み中の goroutine に中止を伝える。
func (m *model) close() {
	m.abortExport()
	m.releasePlayback()
	m.loadGen++
	if m.cancelLoading != nil {
		m.cancelLoading()
		m.cancelLoading = nil
	}
}

// drop はドロップされたパスを種類に分けて状態機械へ渡す。
func (m *model) drop(paths []string) {
	if m.exportActive() {
		return
	}
	items := make([]editor.DropItem, 0, len(paths))
	for _, p := range paths {
		info, err := os.Stat(p)
		isDir := err == nil && info.IsDir()
		items = append(items, editor.DropItem{Kind: editor.ClassifyDrop(p, isDir), Path: p})
	}
	m.apply(items...)
}

func (m *model) apply(items ...editor.DropItem) {
	before := m.state.ImagesDir()
	start := m.state.Drop(items...)
	if m.state.ImagesDir() != before {
		m.countImages()
	}
	if start {
		m.startLoad()
	}
	m.changed()
}

// startLoad は素材の読み込みを別 goroutine で始める。前の読み込みは中止し、その結果は捨てる。
func (m *model) startLoad() {
	if m.cancelLoading != nil {
		m.cancelLoading()
	}
	m.releasePlayback()
	m.loadGen++
	gen := m.loadGen
	ctx, cancel := context.WithCancel(context.Background())
	m.cancelLoading = cancel
	m.progress = Progress{Stage: StageImages, Total: m.imageCount}
	images, audio := m.state.ImagesDir(), m.state.AudioPath()
	if m.cfg.OnLoad != nil {
		m.cfg.OnLoad(images, audio)
	}
	post := m.ctx.Post
	go func() {
		defer cancel()
		mat, err := m.cfg.Load(ctx, images, audio, func(p Progress) {
			post(func() {
				if gen == m.loadGen {
					m.progress = p
					m.changed()
				}
			})
		})
		post(func() {
			if gen != m.loadGen {
				return // 新しい読み込みが始まった（または閉じた）ので、この結果は捨てる
			}
			m.finishLoad(mat, err)
		})
	}()
}

// finishLoad は読み込みの結果を状態機械へ渡す。
func (m *model) finishLoad(mat *Material, err error) {
	m.cancelLoading = nil
	if err != nil {
		kind := editor.ProblemLoadFailed
		var le *LoadError
		if errors.As(err, &le) {
			kind = le.Kind
		}
		log.Printf("読み込みに失敗: %v", err)
		m.state.LoadFailed(kind, err.Error())
	} else {
		m.state.LoadSucceeded(mat.Detect)
		if err := m.prepareMaterial(mat); err != nil {
			log.Print(err)
			m.state.LoadFailed(editor.ProblemLoadFailed, err.Error())
		}
	}
	m.changed()
}

// pickImages・pickAudio はカードのクリックで選択ダイアログを開く。ダイアログは別 goroutine で開き、結果を画面のスレッドへ戻す。
func (m *model) pickImages() { m.pickWith(m.cfg.PickImagesDir, editor.DropImages) }
func (m *model) pickAudio()  { m.pickWith(m.cfg.PickAudioFile, editor.DropAudio) }

func (m *model) pickWith(pick func() (string, bool), kind editor.DropKind) {
	if m.exportActive() {
		return
	}
	if m.state.Phase() == editor.PhaseLoading {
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

// materialName はヘッダーの素材名。音楽ファイルの名前（なければ画像フォルダの名前）。
func (m *model) materialName() string {
	m.rev.Get()
	switch {
	case m.state.Phase() == editor.PhasePreview:
		return filepath.Base(m.state.ImagesDir()) + " · " + filepath.Base(m.state.AudioPath())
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
	view, _ := newRoot(cfg)
	return view
}

// newRoot は model とそのビルダーを返す。model はビルダーの外で作るので、ビルダーが再実行されても状態は消えない。
func newRoot(cfg Config) (view func(), m *model) {
	m = newModel(cfg)
	return func() {
		m.begin(ui.Current())
		ui.Shortcut(0, ui.KeyEscape, func() {
			if m.escape() || (m.cfg.Modal != nil && m.cfg.Modal()) {
				return
			}
			m.cfg.Quit()
		})
		m.bindKeys()
		m.bindEffects()
		m.bindExportKeys()
		ui.Column().Style(pageStyle).OnFileDrop(m.drop).Children(func() {
			Header(HeaderOptions{Material: m.materialName, Actions: m.headerActions})
			ui.Dynamic(func() {
				m.rev.Get()
				switch m.state.Phase() {
				case editor.PhaseWaiting:
					m.waitingScreen()
				case editor.PhaseLoading:
					m.loadingScreen()
				case editor.PhaseError:
					m.errorScreen()
				default:
					m.editorScreen()
				}
			})
			m.exportOverlay()
		})
	}, m
}

// Run はウィンドウを開き、閉じるまで戻らない。閉じたら読み込み中の goroutine へ中止を伝える。
func Run(cfg Config) error {
	view, m := newRoot(cfg)
	defer m.close()
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
			Title:     WindowTitle,
			Width:     WindowWidth,
			Height:    WindowHeight,
			MinWidth:  WindowMinWidth,
			MinHeight: WindowMinHeight,
			Content:   ui.View(view),
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Printf("mygo: %v", err)
		return err
	}
	return nil
}
