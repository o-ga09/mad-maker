// Package ui は MyGo の画面を提供する。MyGo に依存するのはこのパッケージだけにする（ADR 0002）。
package ui

import (
	"log"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Config は画面の外から差し込むもの。テストでは Quit を差し替える。
type Config struct {
	// Material はヘッダーに出す素材名。nil なら出さない。
	Material func() string
	// Modal はダイアログ表示中に true を返す。このとき Esc ではアプリを終了しない（9.1.1）。nil なら常に false。
	Modal func() bool
	// Quit は終了の要求。nil なら mygo.App.Quit。
	Quit func()
}

var pageStyle = s.Of(
	s.Width(s.Fill), s.Height(s.Fill),
	s.Background(ColorBackground), s.TextColor(ColorText),
	s.FontSize(FontSizeBody), s.Font(FontFamily),
)

// Root はウィンドウの内容を作る。ヘッダーの下に各画面が入る。
func Root(cfg Config) func() {
	quit := cfg.Quit
	if quit == nil {
		quit = mygo.App.Quit
	}
	return func() {
		ui.Shortcut(0, ui.KeyEscape, func() {
			if cfg.Modal != nil && cfg.Modal() {
				return
			}
			quit()
		})
		ui.Column().Style(pageStyle).Children(func() {
			Header(HeaderOptions{Material: cfg.Material})
		})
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
