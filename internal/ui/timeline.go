package ui

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/o-ga09/mad-maker/internal/editor"
	"github.com/o-ga09/mad-maker/internal/effect"
)

// タイムラインの寸法（DIP）。上から目盛り・画像トラック・エフェクトトラック・音楽（波形）。
const (
	rulerH      = 20
	imageTrackH = 36
	effectH     = 22
	trackGap    = 4
	waveTop     = rulerH + trackGap + imageTrackH + trackGap + effectH + trackGap
	// PeaksPerSecond は波形のデータの細かさ（1 秒あたりのバケット数）。読み込み時に 1 回だけ計算する。
	PeaksPerSecond = 100
)

const timelineTitle = "TIMELINE"

var (
	tlHeaderRow = s.Of(s.Width(s.Fill), s.Gap(SpaceM), s.Align(s.Center))
	tlRange     = s.Of(s.Font(FontFamilyMono), s.FontSize(FontSizeSmall), s.TextColor(ColorTextMuted))
	legendItem  = s.Of(s.Gap(SpaceXS), s.Align(s.Center))
	canvasStyle = s.Of(s.Width(s.Fill), s.Grow(1), s.Overflow(s.Clip), s.Cursor(s.CursorPointer))
	clipBase    = s.Of(
		s.Position(s.Absolute), s.Top(rulerH+trackGap), s.Height(imageTrackH),
		s.Radius(6), s.Padding(0, SpaceS), s.Align(s.Center), s.Overflow(s.Clip),
		s.BorderWidth(1), s.BorderColor(ColorBackground),
	)
	clipText   = s.Of(s.FontSize(FontSizeSmall), s.FontWeight(WeightBold), s.TextColor(ColorOnClip))
	barLabel   = s.Of(s.Position(s.Absolute), s.Top(2), s.PaddingX(3), s.Font(FontFamilyMono), s.FontSize(FontSizeTiny), s.TextColor(ColorTextMuted))
	effectMark = s.Of(
		s.Position(s.Absolute), s.Top(rulerH+trackGap+imageTrackH+trackGap), s.Height(effectH),
		s.Align(s.Center), s.Justify(s.Center), s.Font(FontFamilyMono), s.FontSize(FontSizeSmall), s.FontWeight(WeightBold),
	)
	playhead = s.Of(s.Position(s.Absolute), s.Top(0), s.Bottom(0), s.Width(2), s.Background(ColorAccent))
)

// effectSymbol はエフェクトの記号（拍ごとに表示する）。
func effectSymbol(k effect.Kind) string {
	switch k {
	case effect.Flash:
		return "F"
	case effect.Zoom:
		return "Z"
	case effect.Shake:
		return "S"
	}
	return ""
}

// clipName は画像のクリップに出す名前（拡張子なし）。名前がなければ「img01」のように番号から作る。
func (m *model) clipName(index int) string {
	if m.material != nil && index < len(m.material.Names) {
		base := filepath.Base(m.material.Names[index])
		return strings.TrimSuffix(base, filepath.Ext(base))
	}
	return fmt.Sprintf("img%02d", index+1)
}

// view は今の再生位置を含む表示範囲。
func (m *model) view() editor.View {
	_, offset := m.state.Params()
	return editor.NewView(m.pos.Peek(), offset, m.interval())
}

// interval は 1 拍の長さ。タイムラインを作り直すときに決める。
func (m *model) interval() time.Duration {
	bpm, _ := m.state.Params()
	if bpm <= 0 {
		return 0
	}
	return time.Duration(float64(time.Minute) / bpm)
}

// timelinePanel は下のタイムライン：見出し行（TIMELINE・表示範囲・凡例）と、目盛り・画像・エフェクト・波形・再生ヘッド。
func (m *model) timelinePanel() {
	ui.Column().Label("timeline-panel").Style(timelinePanel).Children(func() {
		ui.Row().Style(tlHeaderRow).Children(func() {
			ui.Text(timelineTitle).Label("timeline-title").Style(sectionTitle)
			ui.Text(func() string {
				m.pos.Get()
				return m.view().RangeText()
			}).Label("timeline-range").Style(tlRange)
			ui.Spacer()
			for _, e := range effectNames {
				ui.Row().Label("legend-" + e.Label).Style(legendItem).Children(func() {
					ui.Box().Style(s.Width(8), s.Height(8), s.Radius(RadiusPill), s.Background(effectColor(e.Kind)))
					ui.Text(e.Label).Style(mutedText)
				})
			}
		})
		ui.Box().Label("timeline-canvas").Ref(&m.timelineEl).Style(canvasStyle).
			Draw(m.drawTimeline).OnPointer(m.timelinePointer).Children(func() {
			m.timelineLabels()
			ui.Box().Label("playhead").Style(playhead, s.Left(func() s.Length {
				return s.Percent(float32(m.view().ClampedX(m.pos.Get())) * 100)
			}))
		})
	})
}

// tlKey は、これが変わったらクリップ・目盛り・記号を作り直す印：表示するページ、タイムラインの作り直し（BPM・間隔・
// オフセット）、エフェクトのオン / オフ。再生位置が同じページの中で動くだけでは変わらない。
type tlKey struct {
	startBeat int
	rev       int
}

// timelineLabels はクリップ（画像名）・小節番号・エフェクトの記号を、ページが変わるときだけ作る。毎フレームは作らない（NFR-03）。
func (m *model) timelineLabels() {
	ui.DynamicOn(func() tlKey {
		m.pos.Get()
		return tlKey{startBeat: m.view().StartBeat, rev: m.tlRev.Get()}
	}, func(tlKey) {
		m.timelineEl.Repaint() // 目盛りと波形はこの画面の Draw が描く
		v := m.view()
		if v.Interval <= 0 || m.tl == nil {
			return
		}
		for i := 0; i < editor.BeatsPerView; i++ {
			if v.IsBarHead(i) {
				ui.Text(fmt.Sprint(v.BarNumber(i))).Label(fmt.Sprintf("bar-%d", v.BarNumber(i))).
					Style(barLabel, s.Left(s.Percent(float32(v.BeatX(i))*100)))
			}
		}
		m.clips = v.Clips(m.tl.Segments(), m.clips[:0])
		for _, c := range m.clips {
			name := m.clipName(c.ImageIndex)
			ui.Box().Label("clip-"+name).Style(clipBase, s.Background(ClipColor(c.ImageIndex)),
				s.Left(s.Percent(float32(c.X0)*100)), s.Width(s.Percent(float32(c.X1-c.X0)*100))).Children(func() {
				ui.Text(name).Style(clipText)
			})
		}
		for i := 0; i < editor.BeatsPerView; i++ {
			n := v.BeatNumber(i)
			if n < 0 || v.Offset+time.Duration(n)*v.Interval >= m.duration() {
				continue
			}
			k := effect.Assign(editor.EffectSeed, n).Kind
			if !m.state.EffectEnabled(k) { // D-09：オフにした種類は表示しない
				continue
			}
			ui.Text(effectSymbol(k)).Label(fmt.Sprintf("mark-%d-%s", n, effectSymbol(k))).
				Style(effectMark, s.TextColor(effectColor(k)), s.Left(s.Percent(float32(v.BeatX(i))*100)), s.Width(s.Percent(100.0/editor.BeatsPerView)))
		}
	})
}

// drawTimeline は拍ごとの線と、音楽の波形を描く。クリップ・記号・小節番号は要素、再生ヘッドも別の要素。
// 波形は読み込み時に計算した Material.Peaks から、1 画素ぶんの時間の最大値を読むだけ（毎フレームの計算はしない）。
func (m *model) drawTimeline(p *ui.Painter, r ui.Rect) {
	if m.tl == nil || m.material == nil {
		return
	}
	v := m.view()
	if v.Interval <= 0 {
		return
	}
	for i := 0; i <= editor.BeatsPerView; i++ {
		c := ColorDivider
		if i < editor.BeatsPerView && v.IsBarHead(i) {
			c = ColorDividerStrong
		}
		x := r.X + float32(v.BeatX(i))*r.W
		p.Fill(ui.Rect{X: x, Y: r.Y, W: 1, H: r.H}, c, 0)
	}
	top := r.Y + waveTop
	h := r.H - waveTop
	if h <= 0 || len(m.material.Peaks) == 0 {
		return
	}
	mid := top + h/2
	cols := int(r.W)
	span := v.Span()
	for x := 0; x < cols; x++ {
		a := v.Start() + time.Duration(float64(x)/float64(cols)*float64(span))
		b := v.Start() + time.Duration(float64(x+1)/float64(cols)*float64(span))
		peak := editor.PeakRange(m.material.Peaks, PeaksPerSecond, a, b)
		if peak <= 0 {
			continue
		}
		half := peak * h / 2
		p.Fill(ui.Rect{X: r.X + float32(x), Y: mid - half, W: 1, H: max(half*2, 1)}, ColorTextMuted, 0)
	}
}

// timelinePointer はクリック / ドラッグでその位置へシークする（D-10）。シーク先は 0〜曲の長さに収める。
func (m *model) timelinePointer(ev ui.PointerEvent) {
	if ev.Button != 0 || (ev.Kind != ui.PointerPress && ev.Kind != ui.PointerMove) {
		return
	}
	w := m.timelineEl.Bounds().W
	if w <= 0 || m.tr == nil || m.state.Phase() != editor.PhasePreview {
		return
	}
	m.seekTo(m.view().SeekTarget(float64(ev.X/w), m.duration()))
	if ev.Kind == ui.PointerPress {
		m.focusStage()
	}
}
