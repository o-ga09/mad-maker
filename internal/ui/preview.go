package ui

import (
	"fmt"
	"path/filepath"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/o-ga09/mad-maker/internal/editor"
	"github.com/o-ga09/mad-maker/internal/effect"
	"github.com/o-ga09/mad-maker/internal/media"
	"github.com/o-ga09/mad-maker/internal/timeline"
)

// Transport は音楽の再生。*audio.Player が満たす。表示する画像とエフェクトは、フレーム数ではなく
// Position（音声の再生位置）を基準に決める（NFR-01）。テストでは時刻を差し替えられる偽物を入れる。
type Transport interface {
	Play()
	Pause()
	Seek(t time.Duration)
	Position() time.Duration
	Playing() bool
	Close()
}

// newTransport は素材の音楽の再生を作る。既定は audio.Player（デコード済みのサンプルを共有する）。
func (c *Config) newTransport(a *media.Audio) Transport {
	if c.NewTransport != nil {
		return c.NewTransport(a)
	}
	return a.NewPlayer()
}

// プレビューの文言と寸法。出力と同じ 1280×720 の論理サイズで描き、枠の大きさに合わせて拡大縮小する。
const (
	frameW, frameH = 1280, 720
	backLabel      = "5 秒戻る"
	forwardLabel   = "5 秒進む"
	playLabel      = "再生"
	pauseLabel     = "一時停止"
)

var (
	stageStyle  = s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0))
	hudStyle    = s.Of(s.Position(s.Absolute), s.Top(SpaceM), s.Left(SpaceM), s.Gap(2), s.Padding(SpaceXS, SpaceS), s.Radius(RadiusCardMin/2), s.Background(ColorHUDBackground))
	hudClock    = s.Of(s.Font(FontFamilyMono), s.FontSize(FontSizeBody), s.FontWeight(WeightBold), s.TextColor(ColorText))
	hudSub      = s.Of(s.Font(FontFamilyMono), s.FontSize(FontSizeSmall), s.TextColor(ColorHUDText))
	imageInfo   = s.Of(s.Position(s.Absolute), s.Bottom(SpaceM), s.Right(SpaceM), s.Padding(SpaceXS, SpaceS), s.Radius(RadiusCardMin/2), s.Background(ColorHUDBackground), s.Font(FontFamilyMono), s.FontSize(FontSizeSmall), s.TextColor(ColorHUDText))
	controlsRow = s.Of(s.Width(s.Fill), s.Gap(SpaceM), s.Align(s.Center), s.Justify(s.Center), s.Padding(SpaceS, 0, 0, 0))
	timeText    = s.Of(s.Font(FontFamilyMono), s.FontSize(FontSizeBody), s.TextColor(ColorTextMuted), s.Width(72))
	skipButton  = s.Of(
		s.Padding(SpaceS, SpaceM), s.Radius(RadiusPill), s.Background(ColorCard),
		s.BorderWidth(1), s.BorderColor(ColorDividerStrong), s.Align(s.Center), s.Justify(s.Center),
	)
	playButton = s.Of(
		s.Width(PlayButtonSize), s.Height(PlayButtonSize), s.Radius(RadiusPill),
		s.Background(ColorAccent), s.Align(s.Center), s.Justify(s.Center),
	)
)

// previewPane は編集画面の中央：再生位置などの HUD を重ねたプレビューと、下の操作列。
func (m *model) previewPane() {
	ui.Column().Label("preview-panel").Style(previewPanel, s.Align(s.Stretch), s.Justify(s.Start), s.Gap(SpaceS)).Children(func() {
		ui.Box().Label("preview-stage").Ref(&m.previewEl).Focusable().FocusRing(false).Style(stageStyle).Draw(m.drawPreview).Children(func() {
			ui.Column().Style(hudStyle).Children(func() {
				ui.Text(func() string { return m.clockText() }).Label("hud-clock").Style(hudClock)
				ui.Text(func() string { return m.hudSubText() }).Label("hud-beat").Style(hudSub)
			})
			ui.Text(func() string { return m.imageInfoText() }).Label("image-info").Style(imageInfo)
		})
		m.controls()
	})
}

// controls は下の操作列：再生位置、5 秒戻る、再生 / 一時停止（ライムの丸ボタン）、5 秒進む、曲の長さ。
func (m *model) controls() {
	ui.Row().Label("controls").Style(controlsRow).Children(func() {
		ui.Text(func() string { return durationText(m.pos.Get()) }).Label("control-pos").Style(timeText)
		m.skip(backLabel, "−5", -editor.SeekStep)
		ui.ButtonBase().Label(func() string {
			if m.playing.Get() {
				return pauseLabel
			}
			return playLabel
		}).Style(playButton).OnClick(m.act(m.togglePlay)).Children(func() {
			ui.Text(func() string {
				if m.playing.Get() {
					return "⏸"
				}
				return "▶"
			}).Style(s.FontSize(FontSizeTitle), s.TextColor(ColorOnAccent))
		})
		m.skip(forwardLabel, "+5", editor.SeekStep)
		ui.Text(func() string { return durationText(m.duration()) }).Label("control-duration").Style(timeText)
	})
}

func (m *model) skip(label, text string, delta time.Duration) {
	ui.ButtonBase().Label(label).Style(skipButton).OnClick(m.act(func() { m.seekBy(delta) })).Children(func() {
		ui.Text(text).Style(s.FontSize(FontSizeBody), s.TextColor(ColorText), s.Font(FontFamilyMono))
	})
}

// act はボタンのクリックハンドラを包む：処理のあと、キーボードのフォーカスをプレビュー（ステージ）へ戻す。
// フォーカスがボタンに残ると、Space が再生 / 一時停止ではなくそのボタンを押してしまうため（7.3）。
func (m *model) act(fn func()) func() {
	return func() {
		fn()
		m.focusStage()
	}
}

// focusStage はフォーカスをプレビューのステージへ移す。画面が作り直されることがあるので、次の処理で今のステージを取り直す。
func (m *model) focusStage() {
	m.ctx.Post(func() { m.previewEl.Focus() })
}

// duration は曲の長さ。読み込み前は 0。
func (m *model) duration() time.Duration {
	if a := m.audio(); a != nil {
		return a.Duration()
	}
	return 0
}

// clockText は再生位置と曲の長さ：「mm:ss.mmm / m:ss」。
func clockText(pos, dur time.Duration) string {
	pos = max(pos, 0)
	ms := int(pos / time.Millisecond)
	return fmt.Sprintf("%02d:%02d.%03d / %s", ms/60000, ms/1000%60, ms%1000, durationText(dur))
}

func (m *model) clockText() string { return clockText(m.pos.Get(), m.duration()) }

// hudSubText は BPM と拍番号（1 始まり。最初の拍の前は 0）。
func (m *model) hudSubText() string {
	m.pos.Get() // 位置が変わったら読み直す
	bpm, _ := m.state.Params()
	if !m.curOK {
		return ""
	}
	return fmt.Sprintf("BPM %.1f · 拍 %d", bpm, m.cur.Beat+1)
}

// imageInfoText は表示中の画像の名前と「n / 全体」。
func (m *model) imageInfoText() string {
	if m.material == nil || len(m.material.Images) == 0 {
		return ""
	}
	m.pos.Get()
	if !m.curOK {
		return ""
	}
	f := m.cur
	name := ""
	if f.ImageIndex < len(m.material.Names) {
		name = filepath.Base(m.material.Names[f.ImageIndex]) + "  "
	}
	return fmt.Sprintf("%s%d / %d", name, f.ImageIndex+1, len(m.material.Images))
}

// frameAt は位置 pos に表示する画像とエフェクト（オフにした種類は打ち消し済み）を返す。
func (m *model) frameAt(pos time.Duration) (editor.Frame, error) {
	if m.tl == nil || m.material == nil {
		return editor.Frame{}, fmt.Errorf("タイムラインがありません")
	}
	bpm, offset := m.state.Params()
	f, err := editor.FrameAt(m.tl, bpm, offset, m.duration(), pos)
	if err != nil {
		return f, err
	}
	f.Effect = m.state.MaskEffects(f.Effect)
	return f, nil
}

// rebuildTimeline は現在の設定（BPM・最初の拍・間隔）でタイムラインを作り直す。設定パネルの変更は再生中でもすぐ反映される。
func (m *model) rebuildTimeline() error {
	if m.material == nil {
		return nil
	}
	bpm, offset := m.state.Params()
	tl, err := timeline.New(timeline.Params{
		BPM: bpm, Offset: offset, Duration: m.duration(),
		ImageCount: len(m.material.Images), BeatsPerSwitch: m.state.BeatsPerSwitch(),
	})
	if err != nil {
		return fmt.Errorf("タイムラインの作成に失敗: %w", err)
	}
	m.tl = tl
	m.tlRev.Update(func(n int) int { return n + 1 })
	m.refreshFrame()
	m.repaintPreview()
	return nil
}

// repaintPreview はプレビューを描き直す（Draw は購読しないので、変わったら呼ぶ）。
func (m *model) repaintPreview() {
	m.previewEl.Repaint()
}

// drawPreview は 1 フレームを描く。ADR 0002 の B 案：配置と変換は書き出しと同じ editor.FitRect / ImageTransform で、
// 1280×720 の論理サイズで描いて枠に合わせて拡大縮小する。画像は読み込み時に作った ui.Bitmap を使い、毎フレームの
// デコードや変換はしない（NFR-03）。位置は m.pos（フレームごとに音声の再生位置から読んだ値）。
func (m *model) drawPreview(p *ui.Painter, r ui.Rect) {
	p.Fill(r, ColorBlack, 0)
	if m.tl == nil || len(m.frames) == 0 {
		return
	}
	f := m.cur
	if !m.curOK || f.ImageIndex >= len(m.frames) {
		return
	}
	paintFrame(p, r, m.frames[f.ImageIndex], f.Effect)
}

// paintFrame は枠 r の中の 16:9 の領域に、画像 bm とエフェクト e を描く。書き出しの render.Renderer.Draw と同じ計算
// （FitRect と ImageTransform）で、1280×720 の論理サイズで描いて枠に合わせる（NFR-02）。
func paintFrame(p *ui.Painter, r ui.Rect, bm *ui.Bitmap, e effect.State) {
	box := editor.FitRect(frameW, frameH, float64(r.W), float64(r.H))
	k := float32(box.W / frameW)
	origin := ui.Rect{X: r.X + float32(box.X), Y: r.Y + float32(box.Y), W: float32(box.W), H: float32(box.H)}
	iw, ih := bm.Size()
	tr := editor.ImageTransform(float64(iw), float64(ih), editor.FitRect(float64(iw), float64(ih), frameW, frameH), e.Zoom, e.ShakeX, e.ShakeY)
	p.Clip(origin, 0, func() {
		p.Transform(ui.Scaling(float32(tr.ScaleX)*k, float32(tr.ScaleY)*k).Then(ui.Translation(origin.X+float32(tr.TX)*k, origin.Y+float32(tr.TY)*k)), func() {
			p.Image(bm, ui.Rect{W: float32(iw), H: float32(ih)}, ui.FillBox)
		})
		if a := e.FlashAlpha; a > 0 {
			p.Fill(origin, ColorWhite.Alpha(float32(a)), 0)
		}
	})
}
