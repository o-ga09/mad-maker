package ui

import (
	"fmt"
	"path/filepath"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/o-ga09/mad-maker/internal/editor"
	"github.com/o-ga09/mad-maker/internal/effect"
)

// 編集画面の文言。
const (
	modeAutoLabel      = "自動検出"
	modeManualLabel    = "手動指定"
	replaceButton      = "素材を入れ替え"
	exportButton       = "mp4 を書き出す（E）"
	bpmSection         = "BPM"
	offsetSection      = "最初の拍の位置"
	intervalSection    = "切り替え間隔"
	effectsSection     = "エフェクト"
	materialSection    = "素材"
	previewPlaceholder = "プレビュー"
	timelinePlaceholer = "タイムライン"
	dropZoneText       = "ここにドロップして差し替え（クリックで音楽を選ぶ）"
	shiftHint          = "↑↓ ±1 · Shift ±0.1"
)

// effectNames はエフェクトのスイッチの並びと名前（色はデザインのエフェクトの色）。
var effectNames = []struct {
	Kind  effect.Kind
	Label string
}{
	{effect.Flash, "フラッシュ"},
	{effect.Zoom, "ズーム"},
	{effect.Shake, "シェイク"},
}

func effectColor(k effect.Kind) s.Color {
	switch k {
	case effect.Flash:
		return ColorEffectFlash
	case effect.Zoom:
		return ColorEffectZoom
	}
	return ColorEffectShake
}

var (
	editorPage = s.Of(s.Width(s.Fill), s.Grow(1), s.Padding(PanelGap), s.Gap(PanelGap))
	middleRow  = s.Of(s.Width(s.Fill), s.Grow(1), s.Gap(PanelGap), s.Wrap(true))
	panelBase  = s.Of(
		s.Padding(SpaceL), s.Gap(SpaceM),
		s.Radius(RadiusPanel), s.Background(ColorPanel),
		s.BorderWidth(1), s.BorderColor(ColorDivider),
	)
	materialPanel = s.Of(panelBase, s.Width(MaterialPanelWidth), s.Height(s.Fill))
	settingsPanel = s.Of(panelBase, s.Width(SettingsPanelWidth), s.Height(s.Fill))
	previewPanel  = s.Of(
		panelBase, s.Grow(1), s.Basis(PreviewMinWidth), s.MinWidth(PreviewMinWidth), s.Height(s.Fill),
		s.Align(s.Center), s.Justify(s.Center), s.Background(ColorBackground),
	)
	timelinePanel = s.Of(panelBase, s.Width(s.Fill), s.Height(TimelineHeight), s.Align(s.Center), s.Justify(s.Center))
	sectionTitle  = s.Of(s.FontSize(FontSizeSmall), s.FontWeight(WeightBold), s.TextColor(ColorTextMuted))
	bodyText      = s.Of(s.FontSize(FontSizeBody), s.TextColor(ColorText))
	mutedText     = s.Of(s.FontSize(FontSizeSmall), s.TextColor(ColorTextMuted))
	monoValue     = s.Of(s.Font(FontFamilyMono), s.FontSize(FontSizeHeader), s.FontWeight(WeightBold), s.TextColor(ColorText))
	monoSmall     = s.Of(s.Font(FontFamilyMono), s.FontSize(FontSizeBody), s.TextColor(ColorText))
	rowCenter     = s.Of(s.Gap(SpaceS), s.Align(s.Center))
	segmentBase   = s.Of(
		s.Padding(SpaceS, SpaceM), s.Radius(RadiusPill), s.FontSize(FontSizeBody),
		s.BorderWidth(1), s.Grow(1), s.Align(s.Center), s.Justify(s.Center),
	)
	segmentOn  = s.Of(segmentBase, s.Background(ColorAccent), s.TextColor(ColorOnAccent), s.BorderColor(ColorAccent))
	segmentOff = s.Of(segmentBase, s.Background(ColorCard), s.TextColor(ColorText), s.BorderColor(ColorDividerStrong))
	stepButton = s.Of(s.Width(40), s.Height(40), s.Radius(RadiusPill), s.Background(ColorCard), s.TextColor(ColorText), s.Align(s.Center), s.Justify(s.Center))
	thumbGrid  = s.Of(s.Width(s.Fill), s.Gap(4), s.Wrap(true))
	thumbCell  = s.Of(s.Width(ThumbCell), s.Gap(2), s.Align(s.Center))
	thumbImage = s.Of(s.Width(ThumbCell), s.Height(ThumbCell*3/4), s.Radius(4), s.Background(ColorCard))
	dropZone   = s.Of(
		s.Padding(SpaceM), s.Radius(RadiusCardMin), s.Align(s.Center), s.Justify(s.Center),
		s.BorderWidth(1), s.BorderStyle(s.Dashed), s.BorderColor(ColorDividerStrong), s.Cursor(s.CursorPointer),
	)
	badgeStyle = s.Of(
		s.Padding(SpaceXS, SpaceM), s.Radius(RadiusPill), s.FontSize(FontSizeSmall), s.FontWeight(WeightBold),
		s.Background(ColorCard), s.TextColor(ColorText), s.Font(FontFamilyMono),
	)
	headerButton = s.Of(s.Padding(SpaceS, SpaceL), s.Radius(RadiusPill), s.FontSize(FontSizeBody))
)

// thumbBorder は表示中の画像のサムネイルをアクセントの枠で強調する。
func thumbBorder(current bool) s.Attr {
	if current {
		return s.Of(s.BorderWidth(2), s.BorderColor(ColorAccent), s.Radius(6))
	}
	return s.Of(s.BorderWidth(2), s.BorderColor(ColorPanel), s.Radius(6))
}

// editorScreen は編集画面の枠：中段に「素材パネル | プレビュー | 設定パネル」、下にタイムライン。
// プレビューとタイムラインは後続の Issue で入れるので、ここでは置き場所だけを用意する。
func (m *model) editorScreen() {
	ui.Column().Label("editor").Style(editorPage).Children(func() {
		ui.Row().Label("middle").Style(middleRow).Children(func() {
			m.materialPanel()
			ui.Column().Label("preview-panel").Style(previewPanel).Children(func() {
				ui.Text(previewPlaceholder).Style(mutedText)
			})
			m.settingsPanel()
		})
		ui.Column().Label("timeline-panel").Style(timelinePanel).Children(func() {
			ui.Text(timelinePlaceholer).Style(mutedText)
		})
	})
}

// headerActions はヘッダーの右側：BPM の状態のバッジ、「素材を入れ替え」、「mp4 を書き出す（E）」。
func (m *model) headerActions() {
	ui.Dynamic(func() {
		m.rev.Get()
		if m.state.Phase() != editor.PhasePreview {
			return
		}
		ui.Text(m.bpmBadge()).Label("bpm-badge").Style(badgeStyle)
		ui.ButtonBase().Label(replaceButton).Style(headerButton, s.Background(ColorCard), s.BorderWidth(1), s.BorderColor(ColorDividerStrong)).OnClick(m.pickImages).Children(func() {
			ui.Text(replaceButton).Style(s.TextColor(ColorText), s.FontSize(FontSizeBody))
		})
		// 書き出しは後続の Issue。ここでは無効表示（アクセントを薄くして、押せないことを示す）。
		ui.ButtonBase().Label(exportButton).Style(headerButton, s.Background(ColorCard), s.BorderWidth(1), s.BorderColor(ColorAccent)).Disabled(true).Children(func() {
			ui.Text(exportButton).Style(s.TextColor(ColorTextMuted), s.FontSize(FontSizeBody))
		})
	})
}

// bpmBadge は BPM の状態：「解析済み · 128.0 BPM」「手動 · 128.0 BPM」。
func (m *model) bpmBadge() string {
	bpm, _ := m.state.Params()
	if m.state.Mode() == editor.BPMManual {
		return fmt.Sprintf("手動 · %.1f BPM", bpm)
	}
	return fmt.Sprintf("解析済み · %.1f BPM", bpm)
}

// materialPanel は左の素材パネル：画像のサムネイル（6 列）、音楽の名前と長さ・サンプルレート、差し替え用のドロップ領域。
func (m *model) materialPanel() {
	ui.Column().Label("material-panel").Style(materialPanel).Children(func() {
		ui.Text(materialSection).Style(sectionTitle)
		ui.Text(fmt.Sprintf("画像 %d 枚", len(m.thumbs))).Label("image-count").Style(bodyText)
		ui.ScrollView().Label("thumbs").Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
			ui.Row().Style(thumbGrid).Children(func() {
				for i, bm := range m.thumbs {
					ui.Column().Label(fmt.Sprintf("thumb-%d", i+1)).Style(thumbCell, thumbBorder(i == m.current)).Children(func() {
						ui.Image(bm).Fit(ui.Contain).Style(thumbImage)
						ui.Text(fmt.Sprint(i + 1)).Style(s.Of(s.FontSize(FontSizeTiny), s.TextColor(ColorTextMuted)))
					})
				}
			})
		})
		if a := m.audio(); a != nil {
			ui.Column().Style(s.Gap(2)).Children(func() {
				ui.Text(filepath.Base(m.state.AudioPath())).Label("audio-name").Style(bodyText)
				ui.Text(fmt.Sprintf("%s · %d Hz", durationText(a.Duration()), a.SampleRate)).Label("audio-info").Style(monoSmall)
			})
		}
		ui.Column().Label("drop-zone").Style(dropZone).OnClick(m.pickAudio).Children(func() {
			ui.Text(dropZoneText).Style(mutedText)
		})
	})
}

// settingsPanel は右の設定パネル：BPM、最初の拍の位置、切り替え間隔、エフェクト。
func (m *model) settingsPanel() {
	ui.Column().Label("settings-panel").Style(settingsPanel).Children(func() {
		if pb := m.state.Problem(); pb.Kind == editor.ProblemDetectFailed {
			// BPM を検出できなかったときは、エラーにせず手動指定に切り替えた旨と理由を出す（8.4）。
			ui.Column().Style(s.Gap(SpaceXS)).Children(func() {
				ui.Text(detectFailedNote).Label("detect-note").Style(noteStyle)
				if pb.Detail != "" {
					ui.Text(pb.Detail).Label("detect-reason").Style(mutedText)
				}
			})
		}
		ui.Text(bpmSection).Style(sectionTitle)
		ui.Row().Style(s.Gap(SpaceS), s.Width(s.Fill)).Children(func() {
			m.segment("mode-auto", modeAutoLabel, m.state.Mode() == editor.BPMAuto, func() { m.setMode(editor.BPMAuto) }).
				Disabled(!m.state.Detect().Detected)
			m.segment("mode-manual", modeManualLabel, m.state.Mode() == editor.BPMManual, func() { m.setMode(editor.BPMManual) })
		})
		bpm, offset := m.state.Params()
		manual := m.state.Mode() == editor.BPMManual
		ui.Row().Style(rowCenter, s.Width(s.Fill), s.Justify(s.Center)).Children(func() {
			m.stepButtonView("BPM を下げる", "−", manual, func() { m.stepBPM(-1) })
			ui.Text(fmt.Sprintf("%.1f", bpm)).Label("bpm-value").Style(monoValue)
			m.stepButtonView("BPM を上げる", "＋", manual, func() { m.stepBPM(1) })
		})
		ui.Text(shiftHint).Style(mutedText)

		ui.Text(offsetSection).Style(sectionTitle)
		ui.Text(fmt.Sprintf("%.3f 秒", offset.Seconds())).Label("offset-value").Style(monoSmall)

		ui.Text(intervalSection).Style(sectionTitle)
		ui.Row().Style(s.Gap(SpaceS), s.Width(s.Fill)).Children(func() {
			for _, n := range []int{1, 2, 4} {
				m.segment(fmt.Sprintf("interval-%d", n), fmt.Sprintf("%d 拍", n), m.state.BeatsPerSwitch() == n, func() { m.setInterval(n) })
			}
		})

		ui.Text(effectsSection).Style(sectionTitle)
		for _, e := range effectNames {
			ui.Row().Label("effect-row-"+e.Label).Style(rowCenter, s.Width(s.Fill)).Children(func() {
				ui.Box().Style(s.Width(10), s.Height(10), s.Radius(RadiusPill), s.Background(effectColor(e.Kind)))
				ui.Text(e.Label).Style(bodyText, s.Grow(1))
				ui.Switch(m.effectOn[e.Kind], "").Label(e.Label)
			})
		}
	})
}

// segment は切り替えの 1 つ。選ばれているものはライムで強調する。
func (m *model) segment(label, text string, on bool, click func()) ui.Element {
	st, fg := segmentOff, ColorText
	if on {
		st, fg = segmentOn, ColorOnAccent
	}
	return ui.ButtonBase().Label(label).Style(st).OnClick(click).Children(func() {
		ui.Text(text).Style(s.TextColor(fg), s.FontSize(FontSizeBody))
	})
}

// stepButtonView は ± のボタン。アイコンだけなので Label（読み上げ用）を付ける。
func (m *model) stepButtonView(label, glyph string, enabled bool, click func()) {
	ui.ButtonBase().Label(label).Style(stepButton).Disabled(!enabled).OnClick(click).Children(func() {
		ui.Text(glyph).Style(s.FontSize(FontSizeTitle), s.TextColor(ColorText))
	})
}
