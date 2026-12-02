package app

import "fmt"

// ExportPhase は書き出しの進行状態。
type ExportPhase int

// 書き出しの進行状態。
const (
	ExportIdle    ExportPhase = iota // 書き出していない
	ExportConfirm                    // 「上書きしますか？」の確認中
	ExportRunning                    // 書き出し中
)

// ExportAction は状態遷移の結果として呼び出し側がすべきこと。
type ExportAction int

// 呼び出し側がすべきこと。
const (
	ExportNone  ExportAction = iota // 何もしない
	ExportStart                     // 書き出しを始める
	ExportAbort                     // 書き出しを中止して途中のファイルを削除する
)

// ExportFlow は E キーから書き出しまでの状態遷移（D-06）。Ebitengine に依存しない。
type ExportFlow struct {
	phase ExportPhase
}

// Phase は現在の状態を返す。
func (f *ExportFlow) Phase() ExportPhase { return f.phase }

// Active は確認中か書き出し中か。このとき Esc はアプリを終了せず、ここで受け取る。
func (f *ExportFlow) Active() bool { return f.phase != ExportIdle }

// Request は E キーが押されたとき呼ぶ。保存先に同名のファイルがあれば確認へ進み、なければ書き出しを始める。
// 確認中・書き出し中は何もしない。
func (f *ExportFlow) Request(destExists bool) ExportAction {
	if f.phase != ExportIdle {
		return ExportNone
	}
	if destExists {
		f.phase = ExportConfirm
		return ExportNone
	}
	f.phase = ExportRunning
	return ExportStart
}

// Answer は確認ダイアログへの答え（Y / Enter なら true、N なら false）。確認中以外は何もしない。
func (f *ExportFlow) Answer(overwrite bool) ExportAction {
	if f.phase != ExportConfirm {
		return ExportNone
	}
	if overwrite {
		f.phase = ExportRunning
		return ExportStart
	}
	f.phase = ExportIdle
	return ExportNone
}

// Cancel は Esc が押されたとき呼ぶ。確認中はプレビューへ戻り、書き出し中は中止する。
func (f *ExportFlow) Cancel() ExportAction {
	switch f.phase {
	case ExportConfirm:
		f.phase = ExportIdle
	case ExportRunning:
		f.phase = ExportIdle
		return ExportAbort
	}
	return ExportNone
}

// Finish は書き出しが成功・失敗のどちらかで終わったとき呼ぶ。
func (f *ExportFlow) Finish() {
	if f.phase == ExportRunning {
		f.phase = ExportIdle
	}
}

// 画面の文字は ebitenutil.DebugPrint で描くため ASCII のみ。

// ExportConfirmText は上書き確認ダイアログの文字列。
const ExportConfirmText = "The output file already exists.\nOverwrite it?\n\n[Y / Enter] Overwrite    [N / Esc] Cancel"

// ExportProgressText は書き出し中の進捗の文字列。
func ExportProgressText(done, total int) string {
	return fmt.Sprintf("Exporting... %d / %d frames  (Esc: cancel)", done, total)
}

// ExportFFmpegMissingText は ffmpeg が見つからないときに画面へ出す文字列。
const ExportFFmpegMissingText = "ffmpeg not found. Install it and add it to PATH (brew install ffmpeg / sudo apt install ffmpeg / winget install ffmpeg)."
