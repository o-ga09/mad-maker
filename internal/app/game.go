// Package app は Ebitengine を使ったアプリ本体（ゲームループ）を提供する。
package app

import (
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

const (
	// WindowWidth はウィンドウの初期幅。
	WindowWidth = 1280
	// WindowHeight はウィンドウの初期高さ。
	WindowHeight = 720
	// WindowTitle はウィンドウのタイトル。
	WindowTitle = "mad-maker"
)

var backgroundColor = color.RGBA{R: 0x1e, G: 0x1e, B: 0x2e, A: 0xff}

// Game は ebiten.Game を実装する。状態遷移は State に任せ、描画・入力の薄い層に徹する。
type Game struct {
	state State
}

// NewGame は Game を生成する。
func NewGame() *Game {
	return &Game{}
}

// Update は毎フレームの更新を行う。Esc キーで終了する。
func (g *Game) Update() error {
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		g.state.RequestQuit()
	}
	if g.state.QuitRequested() {
		return ebiten.Termination
	}
	return nil
}

// Draw は背景を塗る。
func (g *Game) Draw(screen *ebiten.Image) {
	screen.Fill(backgroundColor)
}

// Layout は論理画面サイズを外側のサイズに合わせる。
func (g *Game) Layout(outsideWidth, outsideHeight int) (int, int) {
	return outsideWidth, outsideHeight
}
