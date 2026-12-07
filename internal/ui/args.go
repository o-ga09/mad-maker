package ui

import (
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/o-ga09/mad-maker/internal/editor"
)

// Args はコマンドライン引数。解釈と終了コードは、削除した Ebitengine 版の cmd/mad-maker と同じ（#45）。
type Args struct {
	ImagesDir      string  // -images
	AudioPath      string  // -audio
	BPM            float64 // -bpm（0 なら自動検出）
	BeatsPerSwitch int     // -switch
	OutPath        string  // -out
}

// UsageError は引数の解釈そのものの失敗（知らない引数・値の形式の誤りなど）。flag が文言を出力済みなので、呼び出し側は重ねて出さない。
// -h / -help のときは Err が flag.ErrHelp になる。
type UsageError struct{ Err error }

func (e *UsageError) Error() string { return "引数の解釈に失敗: " + e.Err.Error() }
func (e *UsageError) Unwrap() error { return e.Err }

// ExitCode は ParseArgs のエラーに対する終了コードと、メッセージを出すべきかを返す。
// 旧 cmd/mad-maker（flag.ExitOnError）に合わせる：-h は 0（使い方は出力済み）、引数の解釈の失敗は 2（出力済み）、
// -switch・-bpm の範囲外は 1（メッセージを出す）。
func ExitCode(err error) (code int, printMessage bool) {
	var ue *UsageError
	switch {
	case err == nil:
		return 0, false
	case errors.Is(err, flag.ErrHelp):
		return 0, false
	case errors.As(err, &ue):
		return 2, false
	}
	return 1, true
}

// ParseArgs は args（os.Args[1:]）を解釈する。使い方などの出力は out へ出す。
func ParseArgs(args []string, out io.Writer) (Args, error) {
	fs := flag.NewFlagSet("mad-maker", flag.ContinueOnError)
	fs.SetOutput(out)
	var a Args
	fs.StringVar(&a.ImagesDir, "images", "", "画像フォルダ（省略時はウィンドウへドロップ）")
	fs.StringVar(&a.AudioPath, "audio", "", "音楽ファイル（mp3 / wav。省略時はウィンドウへドロップ）")
	fs.Float64Var(&a.BPM, "bpm", 0, "BPM（省略時は自動検出）。指定すると BPM は手動指定になる")
	fs.IntVar(&a.BeatsPerSwitch, "switch", 1, "何拍ごとに画像を切り替えるか（1 / 2 / 4）")
	fs.StringVar(&a.OutPath, "out", "", "mp4 の書き出し先（省略時は音楽ファイルと同じフォルダの <音楽ファイル名>_mad.mp4）")
	if err := fs.Parse(args); err != nil {
		// 使い方とエラーの文言は flag がすでに out へ出している。
		return Args{}, &UsageError{Err: err}
	}
	if !editor.ValidBeatsPerSwitch(a.BeatsPerSwitch) {
		return Args{}, fmt.Errorf("-switch は 1 / 2 / 4 のいずれかを指定してください: %d", a.BeatsPerSwitch)
	}
	if a.BPM > 0 && !editor.ValidBPM(a.BPM) {
		return Args{}, fmt.Errorf("-bpm は %.0f〜%.0f の範囲で指定してください: %v", editor.MinBPM, editor.MaxBPM, a.BPM)
	}
	return a, nil
}

// StateInit は引数から状態機械の起動時の指定を作る。
func (a Args) StateInit() editor.StateInit {
	return editor.StateInit{ImagesDir: a.ImagesDir, AudioPath: a.AudioPath, BPM: a.BPM, BeatsPerSwitch: a.BeatsPerSwitch}
}
