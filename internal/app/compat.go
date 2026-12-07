package app

import "github.com/o-ga09/mad-maker/internal/editor"

// cmd/mad-maker が使う editor の公開要素の別名。Issue #35 の対象範囲外の cmd/ を変えずに移すための橋渡しで、
// cmd/ が editor を直接参照するようになったら削除する。
type (
	// StateInit は editor.StateInit の別名。
	StateInit = editor.StateInit
	// DetectResult は editor.DetectResult の別名。
	DetectResult = editor.DetectResult
)

// 境界値と検証関数の別名。
const (
	MinBPM = editor.MinBPM
	MaxBPM = editor.MaxBPM
)

// ValidBPM は editor.ValidBPM を呼ぶ。
func ValidBPM(bpm float64) bool { return editor.ValidBPM(bpm) }

// ValidBeatsPerSwitch は editor.ValidBeatsPerSwitch を呼ぶ。
func ValidBeatsPerSwitch(n int) bool { return editor.ValidBeatsPerSwitch(n) }
