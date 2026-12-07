package ui

import s "github.com/egoist/mygo/style"

// デザイントークン（docs/design/README.md。TaviNikkiy デザインシステムのダークテーマ）。
// 画面のコードは色や寸法の値を直接書かず、ここの定数と変数を使う。

// 色の 16 進表記。
const (
	hexBackground = "#141414"
	hexPanel      = "#1e1e1e"
	hexCard       = "#2b2b2b"
	hexDivider    = "#303030"
	hexDividerStr = "#383838"
	hexText       = "#f0f0f0"
	hexTextMuted  = "#bdbdbd" // #a0a0a0 未満の暗さは文字に使わない
	hexAccent     = "#c4e840"
	hexOnAccent   = "#3a4800"
	hexError      = "#ff6b6b"
	hexErrorBg    = "#3a1f1f"
	hexSuccess    = "#66bb6a"

	hexEffectFlash = "#f0f0f0"
	hexEffectZoom  = "#4ecfd4"
	hexEffectShake = "#ff9f43"

	hexOnClip = "#1a1a1a" // 画像クリップの上の文字
)

// 色。
var (
	ColorBackground    = s.Hex(hexBackground)
	ColorPanel         = s.Hex(hexPanel)
	ColorCard          = s.Hex(hexCard)
	ColorDivider       = s.Hex(hexDivider)
	ColorDividerStrong = s.Hex(hexDividerStr)
	ColorText          = s.Hex(hexText)
	ColorTextMuted     = s.Hex(hexTextMuted)
	ColorAccent        = s.Hex(hexAccent)
	ColorOnAccent      = s.Hex(hexOnAccent)
	ColorError         = s.Hex(hexError)
	ColorErrorBg       = s.Hex(hexErrorBg)
	ColorSuccess       = s.Hex(hexSuccess)

	ColorEffectFlash = s.Hex(hexEffectFlash)
	ColorEffectZoom  = s.Hex(hexEffectZoom)
	ColorEffectShake = s.Hex(hexEffectShake)

	ColorOnClip = s.Hex(hexOnClip)
)

// ClipColors は画像クリップの色。順に循環する。
var ClipColors = [...]s.Color{
	s.Hex("#ff6bad"), s.Hex("#4ecfd4"), s.Hex("#c3b0e0"),
	s.Hex("#5ab6f6"), s.Hex("#ff9f43"), s.Hex("#c4e840"),
}

// ClipColor は i 番目の画像クリップの色を返す（循環する）。
func ClipColor(i int) s.Color {
	n := len(ClipColors)
	return ClipColors[((i%n)+n)%n]
}

// 角丸（DIP）。ボタンは完全な丸（RadiusPill）、アイコンの台座は 32%（RadiusIconPercent）。
const (
	RadiusPanel       = 20
	RadiusCardMin     = 16
	RadiusCardMax     = 32
	RadiusPill        = 999
	RadiusIconPercent = 32
)

// 余白（DIP）。
const (
	SpaceXS = 4
	SpaceS  = 8
	SpaceM  = 12
	SpaceL  = 16
	SpaceXL = 24
)

// 文字の大きさ（DIP）と太さ。太さは 400 / 700 のみ。数値はモノスペース。
const (
	FontSizeSmall  = 12
	FontSizeBody   = 14
	FontSizeTitle  = 18
	FontSizeHeader = 20
)

// 文字の太さ。
const (
	WeightRegular = 400
	WeightBold    = 700
)

// FontFamily と FontFamilyMono は文字のフォント（システムフォント）。
const (
	FontFamily     = "ui-sans-serif, system-ui"
	FontFamilyMono = "ui-monospace, monospace"
)

// ウィンドウの大きさ（DIP）。最小サイズは既定サイズと同じ（D-14）。
const (
	WindowTitle     = "mad-maker"
	WindowWidth     = 1280
	WindowHeight    = 720
	WindowMinWidth  = 1280
	WindowMinHeight = 720
)

// ヘッダーの寸法（DIP）。
const (
	HeaderHeight = 64
	LogoSize     = 36
)

// 素材待ち画面の寸法・文字の大きさ（DIP）。
const (
	CardWidth       = 360
	FontSizeDisplay = 32
)

// 編集画面の寸法（DIP）。
const (
	MaterialPanelWidth = 264
	SettingsPanelWidth = 300
	TimelineHeight     = 224
	PanelGap           = 8
	PreviewMinWidth    = 480
	ThumbCols          = 6
	ThumbSize          = 72 // サムネイルの長い辺（画素。表示は ThumbCols 列に収まる大きさの 2 倍）
	ThumbCell          = 34
	FontSizeTiny       = 10
)

// PlayButtonSize は再生ボタン（ライムの丸）の直径（DIP）。
const PlayButtonSize = 48

// 白と黒（エフェクトのフラッシュとプレビューの余白）。
var (
	ColorWhite = s.Hex("#ffffff")
	ColorBlack = s.Hex("#000000")
)

// プレビューの HUD（画像に重なる文字）の背景と文字の色。明るい画像の上でも文字のコントラストを 4.5:1 以上に保つ。
var (
	ColorHUDBackground = ColorBlack.Alpha(0.6)
	ColorHUDText       = s.Hex("#f0f0f0")
)
