// mad-maker は画像と音楽から MAD 動画を作るデスクトップアプリ。UI は MyGo（internal/ui）。
package main

import (
	"fmt"
	"os"

	"github.com/o-ga09/mad-maker/internal/ui"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	args, err := ui.ParseArgs(os.Args[1:], os.Stderr)
	if err != nil {
		return err
	}
	return ui.Run(ui.Config{Init: args.StateInit(), OutPath: args.OutPath})
}
