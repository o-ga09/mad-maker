package ui

import (
	"fmt"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/o-ga09/mad-maker/internal/editor"
)

// 読み込み中・エラー・プレビュー（仮）の画面の文言。
const (
	loadingText        = "読み込み中…"
	stageDone          = "完了"
	stageRunning       = "進行中"
	stagePending       = "未着手"
	stageAnalysisTitle = "BPM と最初の拍を解析中"
	errorTitle         = "読み込めませんでした"
	errorNextStep      = "画像のフォルダと .mp3 / .wav を、このウィンドウにドロップし直してください。"
	errorStays         = "アプリは終了しません。"
	previewText        = "プレビュー可能です（編集画面は後続の Issue で作ります）"
	detectFailedNote   = "BPM を自動で検出できなかったため、手動指定に切り替えました。"
)

var (
	stageRow   = s.Of(s.Gap(SpaceM), s.Align(s.Center), s.Padding(SpaceS, 0))
	stageTitle = s.Of(s.FontSize(FontSizeBody), s.TextColor(ColorText))
	stageDim   = s.Of(s.FontSize(FontSizeBody), s.TextColor(ColorTextMuted))
	stagesCard = s.Of(
		s.Width(CardWidth*2), s.Padding(SpaceXL), s.Gap(SpaceS),
		s.Radius(RadiusPanel), s.Background(ColorPanel),
		s.BorderWidth(1), s.BorderColor(ColorDivider),
	)
	errorCard = s.Of(
		s.Width(CardWidth*2), s.Padding(SpaceXL), s.Gap(SpaceM),
		s.Radius(RadiusPanel), s.Background(ColorErrorBg),
		s.BorderWidth(2), s.BorderStyle(s.Solid), s.BorderColor(ColorError),
	)
	errorTitleStyle  = s.Of(s.FontSize(FontSizeTitle), s.FontWeight(WeightBold), s.TextColor(ColorError))
	errorBodyStyle   = s.Of(s.FontSize(FontSizeBody), s.TextColor(ColorText))
	errorDetailStyle = s.Of(s.FontSize(FontSizeSmall), s.TextColor(ColorTextMuted))
	noteStyle        = s.Of(
		s.FontSize(FontSizeBody), s.TextColor(ColorText), s.Background(ColorCard),
		s.Padding(SpaceS, SpaceL), s.Radius(RadiusCardMin),
	)
)

// stageState は段階 st の表示（完了・進行中・未着手）。
func stageState(current, st Stage) string {
	switch {
	case current > st:
		return stageDone
	case current == st:
		return stageRunning
	}
	return stagePending
}

// durationText は曲の長さを m:ss にする。
func durationText(d time.Duration) string {
	sec := int(d.Round(time.Second) / time.Second)
	return fmt.Sprintf("%d:%02d", sec/60, sec%60)
}

// stageRowView は 3 段階のうち 1 行。進行中ならスピナーを付ける。
func stageRowView(label, title string, state string, extra func()) {
	ui.Row().Label(label).Style(stageRow).Children(func() {
		if state == stageRunning {
			ui.Spinner().Label(label + "-spinner")
		}
		ui.Text(title).Label(label + "-title").Style(chooseStyle(state))
		ui.Spacer()
		ui.Text(state).Label(label + "-state").Style(chooseStyle(state))
	})
	if extra != nil {
		extra()
	}
}

func chooseStyle(state string) s.Attr {
	if state == stagePending {
		return stageDim
	}
	return stageTitle
}

// loadingScreen は読み込み中の画面：3 段階の進み具合。値は取れるものだけを出す（画像の枚数、曲の長さ）。
func (m *model) loadingScreen() {
	p := m.progress
	ui.Column().Style(waitingPage).Children(func() {
		ui.Text(loadingText).Label("loading").Style(headingStyle)
		ui.Column().Label("stages").Style(stagesCard).Children(func() {
			total := p.Total
			if total == 0 {
				total = m.imageCount
			}
			stageRowView("stage-images", fmt.Sprintf("画像のデコード（%d / %d）", p.Done, total), stageState(p.Stage, StageImages), func() {
				if total > 0 {
					ui.ProgressBar(float64(p.Done)/float64(total)).Label("images-progress").Style(s.Height(8), s.Radius(4))
				}
			})
			audioTitle := "音楽のデコード"
			if p.Stage >= StageAnalysis {
				audioTitle = fmt.Sprintf("音楽のデコード（%s）", durationText(p.AudioDuration))
			}
			stageRowView("stage-audio", audioTitle, stageState(p.Stage, StageAudio), nil)
			stageRowView("stage-analysis", stageAnalysisTitle, stageState(p.Stage, StageAnalysis), nil)
		})
	})
}

// errorScreen は読み込み・解析の失敗の画面：赤の枠のカードに、原因と次の手順を出す。アプリは終了しない（NFR-07）。
func (m *model) errorScreen() {
	pb := m.state.Problem()
	ui.Column().Style(waitingPage).Children(func() {
		ui.Column().Label("error-card").Style(errorCard).Children(func() {
			ui.Text(errorTitle).Label("error-title").Style(errorTitleStyle)
			ui.Text(ProblemText(pb)).Label("error-cause").Style(errorBodyStyle)
			if pb.Detail != "" {
				ui.Text(pb.Detail).Label("error-detail").Style(errorDetailStyle)
			}
			ui.Text(errorNextStep).Label("error-next").Style(errorBodyStyle)
			ui.Text(errorStays).Label("error-stays").Style(errorDetailStyle)
		})
	})
}

// previewScreen はプレビュー可能になったときの仮の画面。編集画面は後続の Issue で作る。
// BPM を検出できなかったときは、エラーにせず手動指定に切り替えたことと理由を出す（8.4）。
func (m *model) previewScreen() {
	ui.Column().Style(waitingPage).Children(func() {
		ui.Text(previewText).Label("preview").Style(headingStyle)
		if pb := m.state.Problem(); pb.Kind == editor.ProblemDetectFailed {
			ui.Column().Style(s.Gap(SpaceS), s.Align(s.Center)).Children(func() {
				ui.Text(detectFailedNote).Label("detect-note").Style(noteStyle)
				if pb.Detail != "" {
					ui.Text(pb.Detail).Label("detect-reason").Style(errorDetailStyle)
				}
			})
		}
	})
}
