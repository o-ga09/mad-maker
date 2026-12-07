// mad-maker は画像と音楽から MAD 動画を作るデスクトップアプリ。UI は MyGo（internal/ui）。
package main

import (
	"fmt"
	"os"

	"github.com/o-ga09/mad-maker/internal/ui"
)

func main() {
	args, err := ui.ParseArgs(os.Args[1:], os.Stderr)
	if err == nil {
		err = ui.Run(ui.Config{Init: args.StateInit(), OutPath: args.OutPath})
	}
	if err != nil {
		code, show := ui.ExitCode(err)
		if show {
			fmt.Fprintln(os.Stderr, err)
		}
		os.Exit(code)
	}
}
