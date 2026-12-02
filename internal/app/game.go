// Package app は Ebitengine を使ったアプリ本体（ゲームループ）を提供する。
package app

import (
	"errors"
	"fmt"
	"image/color"
	"io/fs"
	"log"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/audio"
	"github.com/hajimehoshi/ebiten/v2/ebitenutil"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/o-ga09/mad-maker/internal/media"
	"github.com/o-ga09/mad-maker/internal/timeline"
)

const (
	// WindowWidth はウィンドウの初期幅。
	WindowWidth = 1280
	// WindowHeight はウィンドウの初期高さ。
	WindowHeight = 720
	// WindowTitle はウィンドウのタイトル。
	WindowTitle = "mad-maker"
)

// Material は読み込み済みの素材。画像は ebiten.Image へ変換済みであること。
type Material struct {
	Images   []*ebiten.Image
	Player   *audio.Player
	Duration time.Duration
	Detect   DetectResult
}

// Loader は画像フォルダと音楽ファイルを読み込む。別 goroutine から呼ばれる。
// 画像が 0 枚のときは media.ErrNoImages を（ラップして）返す。
type Loader func(imagesDir, audioPath string) (*Material, error)

// Options は NewGame の入力。
type Options struct {
	Loader Loader
	Init   StateInit
}

type loadResult struct {
	m   *Material
	err error
}

// Game は ebiten.Game を実装する。状態遷移は State に任せ、描画・入力の薄い層に徹する。
type Game struct {
	state  State
	loader Loader
	result chan loadResult // 読み込み中だけ結果を待つ

	mat *Material
	tl  *timeline.Timeline

	playing bool // 再生中（一時停止・停止中は false）
	ended   bool // 曲の終わりまで再生して停止した

	footer string // 設定・操作説明。設定が変わったときだけ作り直す

	white   *ebiten.Image
	op      ebiten.DrawImageOptions
	flashOp ebiten.DrawImageOptions
}

// NewGame は Game を生成する。画像フォルダと音楽ファイルが指定されていれば読み込みを始める。
func NewGame(opts Options) (*Game, error) {
	if opts.Loader == nil {
		return nil, errors.New("Loader が必要です")
	}
	white := ebiten.NewImage(1, 1)
	white.Fill(color.White)
	g := &Game{
		state:  NewState(opts.Init),
		loader: opts.Loader,
		result: make(chan loadResult, 1),
		white:  white,
	}
	if g.state.Phase() == PhaseLoading {
		g.startLoad()
	}
	return g, nil
}

func (g *Game) startLoad() {
	dir, path := g.state.ImagesDir(), g.state.AudioPath()
	go func() {
		m, err := g.loader(dir, path)
		g.result <- loadResult{m: m, err: err}
	}()
}

// position は表示の基準になる再生位置。フレーム数ではなく音声プレイヤーの位置を使う。
func (g *Game) position() time.Duration {
	if g.ended {
		return g.mat.Duration
	}
	return min(g.mat.Player.Position(), g.mat.Duration)
}

func (g *Game) togglePlay() error {
	p := g.mat.Player
	if g.playing {
		p.Pause()
		g.playing = false
		return nil
	}
	if g.ended {
		if err := p.SetPosition(0); err != nil {
			return fmt.Errorf("先頭へ戻せません: %w", err)
		}
		g.ended = false
	}
	p.Play()
	g.playing = true
	return nil
}

func (g *Game) seekBy(delta time.Duration) error {
	target, atEnd := SeekTarget(g.position(), delta, g.mat.Duration)
	if err := g.mat.Player.SetPosition(target); err != nil {
		return fmt.Errorf("再生位置を移動できません: %w", err)
	}
	g.ended = atEnd
	if atEnd {
		g.mat.Player.Pause()
		g.playing = false
	}
	return nil
}

// rebuildTimeline は現在の設定でタイムラインを作り直す。失敗したらエラー状態にする。
func (g *Game) rebuildTimeline() {
	bpm, offset := g.state.Params()
	tl, err := timeline.New(timeline.Params{
		BPM: bpm, Offset: offset, Duration: g.mat.Duration,
		ImageCount: len(g.mat.Images), BeatsPerSwitch: g.state.BeatsPerSwitch(),
	})
	if err != nil {
		g.state.LoadFailed(ProblemLoadFailed, fmt.Sprintf("タイムラインの作成に失敗: %v", err))
		log.Print(g.state.Problem().Detail)
		g.releaseMaterial()
		return
	}
	g.tl = tl
	g.footer = g.state.SettingsText() + "\n" + ControlsText
	if t := ProblemText(g.state.Problem()); t != "" {
		g.footer += "\n" + t
	}
}

// releaseMaterial は読み込み済みの素材の再生を止めて手放す。
func (g *Game) releaseMaterial() {
	if g.mat == nil {
		return
	}
	g.mat.Player.PauseAndStopReading()
	g.mat, g.tl = nil, nil
	g.playing, g.ended = false, false
}

// pollLoad は読み込みの完了を待たずに確認し、終わっていれば結果を反映する。
func (g *Game) pollLoad() {
	if g.state.Phase() != PhaseLoading {
		return
	}
	select {
	case r := <-g.result:
		g.releaseMaterial()
		if r.err != nil {
			kind := ProblemLoadFailed
			if errors.Is(r.err, media.ErrNoImages) {
				kind = ProblemNoImages
			}
			g.state.LoadFailed(kind, r.err.Error())
			log.Print(r.err)
			return
		}
		if r.m.Detect.Err != "" {
			log.Printf("BPM を検出できませんでした: %s", r.m.Detect.Err)
		}
		g.mat = r.m
		g.state.LoadSucceeded(r.m.Detect)
		g.rebuildTimeline()
		if g.mat == nil {
			return
		}
		g.mat.Player.Play()
		g.playing = true
	default:
	}
}

// handleDrops はこのフレームにドロップされたファイルを受け取る。
func (g *Game) handleDrops() {
	files := ebiten.DroppedFiles()
	if files == nil {
		return
	}
	ents, err := fs.ReadDir(files, ".")
	if err != nil || len(ents) == 0 {
		return
	}
	items := make([]DropItem, 0, len(ents))
	for _, e := range ents {
		path := e.Name()
		if a, ok := e.(ebiten.AbsPather); ok {
			path = a.AbsPath()
		}
		items = append(items, DropItem{Kind: ClassifyDrop(path, e.IsDir()), Path: path})
	}
	if g.state.Drop(items...) {
		g.startLoad()
	}
	if p := g.state.Problem(); p.Kind == ProblemUnsupportedFile {
		log.Printf("対応していないファイル: %s", p.Detail)
	}
}

// handleSettingsKeys は B でモード、↑ / ↓ で手動 BPM、S で切り替え間隔を変える。
func (g *Game) handleSettingsKeys() {
	changed := false
	if inpututil.IsKeyJustPressed(ebiten.KeyB) {
		g.state.ToggleMode()
		changed = true
	}
	step := BPMStep
	if ebiten.IsKeyPressed(ebiten.KeyShiftLeft) || ebiten.IsKeyPressed(ebiten.KeyShiftRight) {
		step = BPMFineStep
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyArrowUp) && g.state.AdjustBPM(step) {
		changed = true
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyArrowDown) && g.state.AdjustBPM(-step) {
		changed = true
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyS) && g.state.CycleBeatsPerSwitch() {
		changed = true
	}
	if changed {
		g.rebuildTimeline()
	}
}

// Update は毎フレームの入力処理を行う。Esc で終了、Space で再生 / 一時停止、← / → で 5 秒移動。
// ファイルのドロップで素材を読み込み直す。
func (g *Game) Update() error {
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		g.state.RequestQuit()
	}
	g.handleDrops()
	g.pollLoad()
	if g.state.Phase() == PhasePreview {
		if err := g.updatePreview(); err != nil {
			return err
		}
	}
	if g.state.QuitRequested() {
		return ebiten.Termination
	}
	return nil
}

func (g *Game) updatePreview() error {
	if inpututil.IsKeyJustPressed(ebiten.KeySpace) {
		if err := g.togglePlay(); err != nil {
			return err
		}
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyArrowLeft) {
		if err := g.seekBy(-SeekStep); err != nil {
			return err
		}
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyArrowRight) {
		if err := g.seekBy(SeekStep); err != nil {
			return err
		}
	}
	g.handleSettingsKeys()
	if g.mat == nil {
		return nil
	}
	// 一時停止していないのに止まっていたら、曲の終わりまで再生し終えている。
	if g.playing && !g.mat.Player.IsPlaying() {
		g.playing = false
		g.ended = true
	}
	return nil
}

// Draw は状態に応じた画面を描く。プレビューでは再生位置に応じた画像とエフェクトを描く。
// 毎フレームのデコードや確保は行わない。
func (g *Game) Draw(screen *ebiten.Image) {
	screen.Fill(color.Black)
	if g.state.Phase() != PhasePreview || g.mat == nil {
		ebitenutil.DebugPrint(screen, ScreenText(&g.state))
		return
	}
	pos := g.position()
	bpm, offset := g.state.Params()
	f, err := FrameAt(g.tl, bpm, offset, g.mat.Duration, pos)
	if err != nil {
		ebitenutil.DebugPrint(screen, err.Error())
		return
	}
	img := g.mat.Images[f.ImageIndex]
	sb, ib := screen.Bounds(), img.Bounds()
	sw, sh := float64(sb.Dx()), float64(sb.Dy())
	iw, ih := float64(ib.Dx()), float64(ib.Dy())
	tr := ImageTransform(iw, ih, FitRect(iw, ih, sw, sh), f.Effect.Zoom, f.Effect.ShakeX, f.Effect.ShakeY)
	g.op.GeoM.Reset()
	g.op.GeoM.Scale(tr.ScaleX, tr.ScaleY)
	g.op.GeoM.Translate(tr.TX, tr.TY)
	g.op.Filter = ebiten.FilterLinear
	screen.DrawImage(img, &g.op)

	if a := f.Effect.FlashAlpha; a > 0 {
		g.flashOp.GeoM.Reset()
		g.flashOp.GeoM.Scale(sw, sh)
		g.flashOp.ColorScale.Reset()
		g.flashOp.ColorScale.ScaleAlpha(float32(a))
		screen.DrawImage(g.white, &g.flashOp)
	}
	ebitenutil.DebugPrint(screen, HUDText(pos, bpm, f.Beat)+"\n"+g.footer)
}

// Layout は論理画面サイズを外側のサイズに合わせる。
func (g *Game) Layout(outsideWidth, outsideHeight int) (int, int) {
	return outsideWidth, outsideHeight
}
