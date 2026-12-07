package app

import "fmt"

// 画面の文字は ebitenutil.DebugPrint で描くため ASCII のみ。

// ExportConfirmText は上書き確認ダイアログの文字列。
const ExportConfirmText = "The output file already exists.\nOverwrite it?\n\n[Y / Enter] Overwrite    [N / Esc] Cancel"

// ExportProgressText は書き出し中の進捗の文字列。
func ExportProgressText(done, total int) string {
	return fmt.Sprintf("Exporting... %d / %d frames  (Esc: cancel)", done, total)
}

// ExportFFmpegMissingText は ffmpeg が見つからないときに画面へ出す文字列。
const ExportFFmpegMissingText = "ffmpeg not found. Install it and add it to PATH (brew install ffmpeg / sudo apt install ffmpeg / winget install ffmpeg)."
