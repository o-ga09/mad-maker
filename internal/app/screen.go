package app

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/o-ga09/mad-maker/internal/editor"
)

// 画面の文字は ebitenutil.DebugPrint で描くため ASCII のみ。日本語の詳細は標準エラーに出す。

// ProblemText は問題を画面に出す文字列にする。問題がなければ空。
func ProblemText(p editor.Problem) string {
	switch p.Kind {
	case editor.ProblemUnsupportedFile:
		return "Unsupported file. Drop a folder of images or an .mp3 / .wav file."
	case editor.ProblemNoImages:
		return "No images found in the folder (.png / .jpg / .jpeg)."
	case editor.ProblemLoadFailed:
		return "Failed to load the files. They may be broken."
	case editor.ProblemDetectFailed:
		return "BPM detection failed. Set the BPM manually."
	}
	return ""
}

// MaterialStatus は素材の指定状況を「画像フォルダ・音楽ファイルのどちらが揃っているか」として返す。
func MaterialStatus(imagesDir, audioPath string) string {
	return fmt.Sprintf("Images folder: %s\nAudio file:    %s", nameOrMissing(imagesDir), nameOrMissing(audioPath))
}

func nameOrMissing(path string) string {
	if path == "" {
		return "(waiting)"
	}
	return filepath.Base(path)
}

// ScreenText は素材待ち・読み込み中・エラーの画面に出す文字列を返す。プレビューでは使わない。
func ScreenText(s *editor.State) string {
	var b strings.Builder
	switch s.Phase() {
	case editor.PhaseWaiting:
		b.WriteString("Drop a folder of images and an .mp3 / .wav file onto this window.\n\n")
	case editor.PhaseLoading:
		b.WriteString("Loading...\n\n")
	case editor.PhaseError:
		b.WriteString("Error. Drop the files again.\n\n")
	}
	b.WriteString(MaterialStatus(s.ImagesDir(), s.AudioPath()))
	if t := ProblemText(s.Problem()); t != "" {
		b.WriteString("\n\n" + t)
	}
	b.WriteString("\n\nEsc: quit")
	return b.String()
}

// ControlsText はプレビュー中の操作の説明。
const ControlsText = "Space: play/pause  Left/Right: seek  B: BPM mode  Up/Down: BPM (Shift: 0.1)  S: interval  E: export mp4  Drop: reload"
