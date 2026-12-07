package ui

import (
	"github.com/egoist/mygo/ui"

	"github.com/o-ga09/mad-maker/internal/editor"
	"github.com/o-ga09/mad-maker/internal/media"
)

// audio は読み込み済みの音楽。読み込み前は nil。
func (m *model) audio() *media.Audio {
	if m.material == nil {
		return nil
	}
	return m.material.Audio
}

// setMode・setInterval・stepBPM は設定パネルとキー操作の共通の入口。状態機械を通し、変わったら画面に伝える。
// プレビュー・書き出しは state.Params() と BeatsPerSwitch() を読むので、次のフレームから反映される。
func (m *model) setMode(mode editor.BPMMode) {
	if m.state.SetMode(mode) {
		m.changed()
	}
}

func (m *model) setInterval(n int) {
	if m.state.SetBeatsPerSwitch(n) {
		m.changed()
	}
}

// stepBPM は BPM を dir（+1 / -1）だけ動かす。Shift を押しながらなら 0.1、そうでなければ 1。
func (m *model) stepBPM(dir float64) {
	step := editor.BPMStep
	if ui.Current().Modifiers()&ui.Shift != 0 {
		step = editor.BPMFineStep
	}
	m.adjustBPM(dir * step)
}

func (m *model) adjustBPM(delta float64) {
	if m.state.AdjustBPM(delta) {
		m.changed()
	}
}

// bindKeys はプレビュー可能なときのキー操作（7.3）：↑ / ↓ で ±1、Shift で ±0.1、B でモード、S で切り替え間隔。
// エフェクトのスイッチは、状態機械へ反映する Effect を置く。
func (m *model) bindKeys() {
	ui.Shortcut(0, ui.KeyUp, func() { m.adjustBPM(editor.BPMStep) })
	ui.Shortcut(0, ui.KeyDown, func() { m.adjustBPM(-editor.BPMStep) })
	ui.Shortcut(ui.Shift, ui.KeyUp, func() { m.adjustBPM(editor.BPMFineStep) })
	ui.Shortcut(ui.Shift, ui.KeyDown, func() { m.adjustBPM(-editor.BPMFineStep) })
	ui.Shortcut(0, ui.KeyB, func() {
		if m.state.Phase() != editor.PhasePreview {
			return
		}
		m.state.ToggleMode()
		m.changed()
	})
	ui.Shortcut(0, ui.KeyS, func() {
		if m.state.CycleBeatsPerSwitch() {
			m.changed()
		}
	})
	for _, e := range effectNames {
		sig := m.effectOn[e.Kind]
		ui.Effect(func() {
			if m.state.SetEffectEnabled(e.Kind, sig.Get()) {
				m.changed()
			}
		})
	}
}
