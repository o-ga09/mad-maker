package ui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// MaterialPlaceholder は素材がまだないときにヘッダーの素材名の欄へ出す文字。
const MaterialPlaceholder = "素材なし"

var (
	headerStyle = s.Of(
		s.Width(s.Fill), s.Height(HeaderHeight),
		s.Padding(0, SpaceXL), s.Gap(SpaceM), s.Align(s.Center),
		s.Background(ColorPanel),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(ColorDivider),
	)
	logoStyle = s.Of(
		s.Width(LogoSize), s.Height(LogoSize),
		s.Align(s.Center), s.Justify(s.Center),
		s.Radius(LogoSize*RadiusIconPercent/100),
		s.Background(ColorAccent), s.TextColor(ColorOnAccent),
		s.FontSize(FontSizeTitle), s.FontWeight(WeightBold),
	)
	titleStyle = s.Of(s.FontSize(FontSizeHeader), s.FontWeight(WeightBold), s.TextColor(ColorText))
	nameStyle  = s.Of(
		s.FontSize(FontSizeBody), s.FontWeight(WeightRegular), s.TextColor(ColorTextMuted),
		s.PaddingX(SpaceM),
	)
	actionsStyle = s.Of(s.Gap(SpaceS), s.Align(s.Center))
)

// HeaderOptions はヘッダーの内容。
type HeaderOptions struct {
	// Material は素材名の表示欄に出す文字。空のときは MaterialPlaceholder を出す。
	Material func() string
	// Actions は右側のボタン置き場に置く要素を作る。nil なら空。
	Actions func()
}

// Header は全画面で共通のヘッダー：ロゴの台座、「mad-maker」、素材名の表示欄、右側のボタン置き場。
func Header(o HeaderOptions) ui.Element {
	return ui.Row().Style(headerStyle).Children(func() {
		ui.Box().Label("logo").Style(logoStyle).Children(func() {
			ui.Text("m")
		})
		ui.Text(WindowTitle).Style(titleStyle)
		ui.Text(func() string {
			if o.Material != nil {
				if name := o.Material(); name != "" {
					return name
				}
			}
			return MaterialPlaceholder
		}).Label("material").Style(nameStyle)
		ui.Spacer()
		ui.Row().Label("actions").Style(actionsStyle).Children(func() {
			if o.Actions != nil {
				o.Actions()
			}
		})
	})
}
