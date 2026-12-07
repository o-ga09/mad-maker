package ui

import (
	"fmt"
	"path/filepath"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/o-ga09/mad-maker/internal/editor"
)

// 素材待ち画面の文言。
const (
	WaitingHeading    = "画像と音楽を入れるだけで、ビートに合わせた MAD に。"
	statusReady       = "OK"
	statusWaiting     = "待機中"
	imagesCardTitle   = "画像フォルダ"
	audioCardTitle    = "音楽ファイル"
	imagesCardHint    = "画像のフォルダをここにドロップ（クリックで選択）"
	audioCardHint     = ".mp3 / .wav をここにドロップ（クリックで選択）"
	commandLineTitle  = "コマンドラインから指定する"
	commandLineSample = "mad-maker -images <画像フォルダ> -audio <音楽ファイル>"
	loadingText       = "読み込み中…"
)

// ProblemText は問題を画面に出す文字列にする。問題がなければ空。
func ProblemText(p editor.Problem) string {
	switch p.Kind {
	case editor.ProblemUnsupportedFile:
		return "対応していないファイルです。画像のフォルダか、.mp3 / .wav をドロップしてください。"
	case editor.ProblemNoImages:
		return "フォルダに画像（.png / .jpg / .jpeg）がありません。"
	case editor.ProblemLoadFailed:
		return "読み込みに失敗しました。ファイルが壊れている可能性があります。"
	case editor.ProblemDetectFailed:
		return "BPM を自動で検出できませんでした。手動で指定してください。"
	}
	return ""
}

var (
	waitingPage = s.Of(
		s.Width(s.Fill), s.Grow(1), s.Align(s.Center), s.Justify(s.Center),
		s.Gap(SpaceXL), s.Padding(SpaceXL),
	)
	headingStyle = s.Of(s.FontSize(FontSizeDisplay), s.FontWeight(WeightBold), s.TextColor(ColorText))
	cardsRow     = s.Of(s.Gap(SpaceXL))
	cardBase     = s.Of(
		s.Width(CardWidth), s.Padding(SpaceXL), s.Gap(SpaceM),
		s.Radius(RadiusPanel), s.Background(ColorPanel),
		s.BorderWidth(2), s.Cursor(s.CursorPointer),
	)
	cardReady   = s.Of(cardBase, s.BorderStyle(s.Solid), s.BorderColor(ColorAccent))
	cardWaiting = s.Of(cardBase, s.BorderStyle(s.Dashed), s.BorderColor(ColorDividerStrong))
	cardTitle   = s.Of(s.FontSize(FontSizeTitle), s.FontWeight(WeightBold), s.TextColor(ColorText))
	cardDetail  = s.Of(s.FontSize(FontSizeBody), s.TextColor(ColorTextMuted))
	chipBase    = s.Of(
		s.Padding(SpaceXS, SpaceM), s.Radius(RadiusPill),
		s.FontSize(FontSizeSmall), s.FontWeight(WeightBold),
	)
	chipReady   = s.Of(chipBase, s.Background(ColorAccent), s.TextColor(ColorOnAccent))
	chipWaiting = s.Of(chipBase, s.Background(ColorCard), s.TextColor(ColorTextMuted))
	hintBox     = s.Of(s.Align(s.Center), s.Gap(SpaceS))
	hintText    = s.Of(s.FontSize(FontSizeBody), s.TextColor(ColorTextMuted))
	codeStyle   = s.Of(
		s.Font(FontFamilyMono), s.FontSize(FontSizeBody), s.TextColor(ColorText),
		s.Padding(SpaceS, SpaceL), s.Radius(RadiusCardMin), s.Background(ColorCard),
	)
	problemStyle = s.Of(
		s.FontSize(FontSizeBody), s.TextColor(ColorError), s.Background(ColorErrorBg),
		s.Padding(SpaceS, SpaceL), s.Radius(RadiusCardMin),
	)
)

// card は素材のカード 1 枚。ready なら「OK」（ライムの枠）、そうでなければ「待機中」（破線の枠）。
func card(label, title string, ready bool, detail string, onClick func()) {
	st, chip, status := cardWaiting, chipWaiting, statusWaiting
	if ready {
		st, chip, status = cardReady, chipReady, statusReady
	}
	ui.Column().Label(label).Style(st).OnClick(onClick).Children(func() {
		ui.Row().Style(s.Gap(SpaceM), s.Align(s.Center)).Children(func() {
			ui.Text(title).Style(cardTitle)
			ui.Spacer()
			ui.Text(status).Label(label + "-status").Style(chip)
		})
		ui.Text(detail).Label(label + "-detail").Style(cardDetail)
	})
}

// waitingScreen は「素材待ち」画面の中身。
func (m *model) waitingScreen() {
	ui.Column().Style(waitingPage).Children(func() {
		ui.Text(WaitingHeading).Style(headingStyle)
		ui.Row().Style(cardsRow).Children(func() {
			dir, audio := m.state.ImagesDir(), m.state.AudioPath()
			card("images-card", imagesCardTitle, dir != "", m.imagesDetail(dir), m.pickImages)
			card("audio-card", audioCardTitle, audio != "", audioDetail(audio), m.pickAudio)
		})
		if t := ProblemText(m.state.Problem()); t != "" {
			ui.Text(t).Label("problem").Style(problemStyle)
		}
		ui.Column().Style(hintBox).Children(func() {
			ui.Text(commandLineTitle).Style(hintText)
			ui.Text(commandLineSample).Style(codeStyle)
		})
	})
}

func (m *model) imagesDetail(dir string) string {
	if dir == "" {
		return imagesCardHint
	}
	name := filepath.Base(dir)
	if n, err := m.cfg.CountImages(dir); err == nil {
		return fmt.Sprintf("%s ・ %d 枚", name, n)
	}
	return name
}

func audioDetail(path string) string {
	if path == "" {
		return audioCardHint
	}
	return filepath.Base(path)
}

// loadingScreen は読み込み中の仮の画面。本来の画面は後続の Issue で作る。
func (m *model) loadingScreen() {
	ui.Column().Style(waitingPage).Children(func() {
		ui.Text(loadingText).Label("loading").Style(headingStyle)
	})
}
