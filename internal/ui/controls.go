package ui

import (
	"log"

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
	if !m.exportActive() && m.state.SetMode(mode) {
		m.settingsChanged()
	}
}

func (m *model) setInterval(n int) {
	if !m.exportActive() && m.state.SetBeatsPerSwitch(n) {
		m.settingsChanged()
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
	if !m.exportActive() && m.state.AdjustBPM(delta) {
		m.settingsChanged()
	}
}

// bindKeys はキー操作（7.3）：Space で再生 / 一時停止、← / → で 5 秒戻る / 進む、↑ / ↓ で BPM ±1、Shift で ±0.1、B でモード、S で切り替え間隔。
// プレビュー可能なとき以外は、状態機械と再生が受け付けない。
func (m *model) bindKeys() {
	ui.Shortcut(0, ui.KeyUp, func() { m.adjustBPM(editor.BPMStep) })
	ui.Shortcut(0, ui.KeyDown, func() { m.adjustBPM(-editor.BPMStep) })
	ui.Shortcut(ui.Shift, ui.KeyUp, func() { m.adjustBPM(editor.BPMFineStep) })
	ui.Shortcut(ui.Shift, ui.KeyDown, func() { m.adjustBPM(-editor.BPMFineStep) })
	ui.Shortcut(0, ui.KeyB, func() {
		if m.state.Phase() != editor.PhasePreview || m.exportActive() {
			return
		}
		m.state.ToggleMode()
		m.settingsChanged()
	})
	ui.Shortcut(0, ui.KeyS, func() {
		if !m.exportActive() && m.state.CycleBeatsPerSwitch() {
			m.settingsChanged()
		}
	})
	ui.Shortcut(0, ui.KeySpace, m.togglePlay)
	ui.Shortcut(0, ui.KeyLeft, func() { m.seekBy(-editor.SeekStep) })
	ui.Shortcut(0, ui.KeyRight, func() { m.seekBy(editor.SeekStep) })
}

// bindEffects はエフェクトのスイッチ（signal）を状態機械へ反映する。キー操作とは別に、ビルダーごとに 1 回だけ登録する。
func (m *model) bindEffects() {
	for _, e := range effectNames {
		sig := m.effectOn[e.Kind]
		ui.Effect(func() {
			if m.exportActive() { // 書き出し中は設定を変えない：スイッチを状態に合わせて戻す
				if sig.Peek() != m.state.EffectEnabled(e.Kind) {
					sig.Set(m.state.EffectEnabled(e.Kind))
				}
				return
			}
			if m.state.SetEffectEnabled(e.Kind, sig.Get()) {
				m.refreshFrame()
				m.tlRev.Update(func(n int) int { return n + 1 })
				m.repaintPreview()
				m.changed()
			}
		})
	}
}

// settingsChanged は BPM・モード・間隔が変わったときに、タイムラインを作り直して画面に伝える。
func (m *model) settingsChanged() {
	if err := m.rebuildTimeline(); err != nil {
		log.Print(err)
		m.state.LoadFailed(editor.ProblemLoadFailed, err.Error())
	}
	m.changed()
}
