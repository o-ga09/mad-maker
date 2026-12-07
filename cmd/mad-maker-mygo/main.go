// mad-maker-mygo は MyGo 版の mad-maker。Ebitengine 版（cmd/mad-maker）からの移行中だけ別のコマンドとして置く（ADR 0002）。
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
