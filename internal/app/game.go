// Package app は Ebitengine を使ったアプリ本体（ゲームループ）を提供する。
package app

import (
	"errors"
	"fmt"
	"image/color"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/audio"
	"github.com/hajimehoshi/ebiten/v2/ebitenutil"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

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

// Config は Game の入力。画像は読み込み時に ebiten.Image へ変換済みであること。
type Config struct {
	Images   []*ebiten.Image
	Player   *audio.Player
	Timeline *timeline.Timeline
	BPM      float64
	Offset   time.Duration
	Duration time.Duration
}

// Game は ebiten.Game を実装する。状態遷移は State に任せ、描画・入力の薄い層に徹する。
type Game struct {
	state State
	cfg   Config

	playing bool // 再生中（一時停止・停止中は false）
	ended   bool // 曲の終わりまで再生して停止した

	white   *ebiten.Image
	op      ebiten.DrawImageOptions
	flashOp ebiten.DrawImageOptions
}

// NewGame は Game を生成し、再生を始める。
func NewGame(cfg Config) (*Game, error) {
	if len(cfg.Images) == 0 || cfg.Player == nil || cfg.Timeline == nil {
		return nil, errors.New("画像・音声・タイムラインがすべて必要です")
	}
	white := ebiten.NewImage(1, 1)
	white.Fill(color.White)
	g := &Game{cfg: cfg, white: white}
	g.cfg.Player.Play()
	g.playing = true
	return g, nil
}

// position は表示の基準になる再生位置。フレーム数ではなく音声プレイヤーの位置を使う。
func (g *Game) position() time.Duration {
	if g.ended {
		return g.cfg.Duration
	}
	return min(g.cfg.Player.Position(), g.cfg.Duration)
}

func (g *Game) togglePlay() error {
	p := g.cfg.Player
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
	target, atEnd := SeekTarget(g.position(), delta, g.cfg.Duration)
	if err := g.cfg.Player.SetPosition(target); err != nil {
		return fmt.Errorf("再生位置を移動できません: %w", err)
	}
	g.ended = atEnd
	if atEnd {
		g.cfg.Player.Pause()
		g.playing = false
	}
	return nil
}

// Update は毎フレームの入力処理を行う。Esc で終了、Space で再生 / 一時停止、← / → で 5 秒移動。
func (g *Game) Update() error {
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		g.state.RequestQuit()
	}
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
	// 一時停止していないのに止まっていたら、曲の終わりまで再生し終えている。
	if g.playing && !g.cfg.Player.IsPlaying() {
		g.playing = false
		g.ended = true
	}
	if g.state.QuitRequested() {
		return ebiten.Termination
	}
	return nil
}

// Draw は再生位置に応じた画像とエフェクトを描く。毎フレームのデコードや確保は行わない。
func (g *Game) Draw(screen *ebiten.Image) {
	screen.Fill(color.Black)
	pos := g.position()
	f, err := FrameAt(g.cfg.Timeline, g.cfg.BPM, g.cfg.Offset, g.cfg.Duration, pos)
	if err != nil {
		ebitenutil.DebugPrint(screen, err.Error())
		return
	}
	img := g.cfg.Images[f.ImageIndex]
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
	ebitenutil.DebugPrint(screen, HUDText(pos, g.cfg.BPM, f.Beat))
}

// Layout は論理画面サイズを外側のサイズに合わせる。
func (g *Game) Layout(outsideWidth, outsideHeight int) (int, int) {
	return outsideWidth, outsideHeight
}
