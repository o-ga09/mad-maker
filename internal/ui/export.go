package ui

import (
	"context"
	"errors"
	"fmt"
	"image"
	"log"
	"os"
	"path/filepath"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/o-ga09/mad-maker/internal/editor"
	"github.com/o-ga09/mad-maker/internal/export"
	"github.com/o-ga09/mad-maker/internal/render"
	"github.com/o-ga09/mad-maker/internal/timeline"
)

// ExportSession は実行中の書き出し（*export.Session が満たす）。テストでは偽物を入れる。
type ExportSession interface {
	WriteFrame(pix []byte) error
	Finish() error
	Abort()
}

// 書き出しの画面の文言。
const (
	exportTitle        = "書き出し中"
	confirmTitle       = "上書きしますか？"
	confirmCancel      = "キャンセル"
	confirmOverwrite   = "上書きして書き出す"
	confirmLossNote    = "上書きすると元のファイルは置き換わります。書き出しをキャンセルしたり失敗したりすると、元のファイルも失われます。"
	confirmKeys        = "N / Esc：キャンセル　·　Y / Enter：上書き"
	exportCancelNote   = "キャンセルすると、途中のファイルは削除されます。"
	exportFormatText   = "mp4（H.264 + AAC）"
	resultOKTitle      = "書き出しました"
	resultFailTitle    = "書き出せませんでした"
	resultClose        = "閉じる"
	exportProgressTick = 33 * time.Millisecond // 進捗を画面へ伝える間隔
)

var (
	overlayStyle = s.Of(
		s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0),
		s.Align(s.Center), s.Justify(s.Center), s.Background(ColorBlack.Alpha(0.75)),
	)
	dialogCard = s.Of(
		s.Width(480), s.Padding(SpaceXL), s.Gap(SpaceM), s.Radius(RadiusPanel),
		s.Background(ColorPanel), s.BorderWidth(1), s.BorderColor(ColorDividerStrong),
	)
	dialogTitle = s.Of(s.FontSize(FontSizeTitle), s.FontWeight(WeightBold), s.TextColor(ColorText))
	dialogBody  = s.Of(s.FontSize(FontSizeBody), s.TextColor(ColorText))
	dialogMuted = s.Of(s.FontSize(FontSizeSmall), s.TextColor(ColorTextMuted))
	warnIcon    = s.Of(s.FontSize(FontSizeDisplay), s.TextColor(ColorEffectShake))
	buttonRow   = s.Of(s.Width(s.Fill), s.Gap(SpaceM), s.Justify(s.End))
	ghostButton = s.Of(
		s.Padding(SpaceS, SpaceL), s.Radius(RadiusPill), s.Background(ColorCard),
		s.BorderWidth(1), s.BorderColor(ColorDividerStrong),
	)
	accentButton = s.Of(s.Padding(SpaceS, SpaceL), s.Radius(RadiusPill), s.Background(ColorAccent))
	infoRow      = s.Of(s.Width(s.Fill), s.Gap(SpaceM))
	infoKey      = s.Of(s.FontSize(FontSizeSmall), s.TextColor(ColorTextMuted), s.Width(80))
	infoValue    = s.Of(s.Font(FontFamilyMono), s.FontSize(FontSizeSmall), s.TextColor(ColorText), s.Grow(1))
)

// exportJob は実行中の書き出し。フレームの描画と ffmpeg への書き込みは別の goroutine で行い、UI を止めない。
type exportJob struct {
	sess    ExportSession
	opts    export.Options
	total   int
	cancel  context.CancelFunc
	done    chan struct{} // goroutine が戻ると閉じる（リークしないことをテストする）
	started time.Time
}

// exportActive は書き出しの確認・実行・結果の表示中か。このとき、プレビューの再生と設定の変更、素材の入れ替えを受け付けない。
func (m *model) exportActive() bool { return m.flow.Active() || m.exportResult != "" }

// exportChanged は書き出しの画面（ダイアログ）を作り直す印を進める。
func (m *model) exportChanged() {
	m.exportRev.Update(func(n int) int { return n + 1 })
	m.changed()
}

// requestExport は「mp4 を書き出す」ボタンと E キー：ffmpeg と保存先を確かめ、同名のファイルがあれば上書き確認へ進む。
func (m *model) requestExport() {
	if m.state.Phase() != editor.PhasePreview || m.exportActive() || m.material == nil {
		return
	}
	if _, err := m.cfg.FindFFmpeg(); err != nil {
		m.exportFailed(err) // インストール方法がわかるメッセージ（9.3）
		return
	}
	m.exportDest = export.OutputPath(m.state.AudioPath(), m.cfg.OutPath)
	if err := export.DefaultOptions(m.state.AudioPath(), m.exportDest).Validate(); err != nil {
		m.exportFailed(fmt.Errorf("書き出せません: %w", err))
		return
	}
	exists, err := m.cfg.FileExists(m.exportDest)
	if err != nil {
		m.exportFailed(fmt.Errorf("保存先を確認できません: %w", err))
		return
	}
	m.pause() // 書き出し中は音を止める。書き出しは再生位置ではなくフレームの時刻から描く
	m.applyExportAction(m.flow.Request(exists))
	m.exportChanged()
}

// answerExport は上書き確認への答え（Y / Enter で上書き、N / Esc でキャンセル）。
func (m *model) answerExport(overwrite bool) {
	if m.flow.Phase() != editor.ExportConfirm {
		return
	}
	m.applyExportAction(m.flow.Answer(overwrite))
	m.exportChanged()
}

// cancelExport は Esc とキャンセルボタン：確認中はプレビューへ戻り、書き出し中は止めて途中のファイルを削除する。
func (m *model) cancelExport() {
	if !m.flow.Active() {
		return
	}
	m.applyExportAction(m.flow.Cancel())
	m.exportChanged()
}

func (m *model) applyExportAction(a editor.ExportAction) {
	switch a {
	case editor.ExportStart:
		m.startExport()
	case editor.ExportAbort:
		m.abortExport()
	}
}

// startExport は書き出しを始める。描画に使うものは、始めた時点の設定の写しを goroutine に渡す（書き出し中は設定を変えられない）。
func (m *model) startExport() {
	opts := export.DefaultOptions(m.state.AudioPath(), m.exportDest)
	sess, err := m.cfg.StartExport(opts)
	if err != nil {
		m.flow.Finish()
		m.exportFailed(err)
		return
	}
	job := &exportJob{
		sess: sess, opts: opts, total: export.TotalFrames(m.duration(), opts.FPS),
		done: make(chan struct{}), started: time.Now(),
	}
	ctx, cancel := context.WithCancel(context.Background())
	job.cancel = cancel
	m.job = job
	m.exportGen++
	gen := m.exportGen
	m.exportDone.Set(0)
	m.exportTotal.Set(job.total)
	st := m.state // 設定の写し（BPM・間隔・エフェクトのオン / オフ）
	tl, images, dur := m.tl, m.material.Images, m.duration()
	post := m.ctx.Post
	go func() {
		defer close(job.done)
		err := runExport(ctx, sess, opts, st, tl, images, dur, func(n int) {
			post(func() {
				if gen == m.exportGen {
					m.exportDone.Set(n)
				}
			})
		})
		cancel()
		post(func() {
			if gen != m.exportGen {
				return // キャンセルされた（または次の書き出しが始まった）ので、この結果は捨てる
			}
			m.finishExport(err)
		})
	}()
}

// runExport は全フレームを描いて ffmpeg へ渡し、終わるのを待つ。ctx が終わったら途中で戻る。UI のスレッドとは別の goroutine で動く。
// プレビューと同じ editor.FrameAt・同じシード・同じエフェクトの状態で、internal/render が 1 フレームずつ描く（NFR-02）。
func runExport(ctx context.Context, sess ExportSession, opts export.Options, st editor.State, tl *timeline.Timeline,
	images []*image.RGBA, dur time.Duration, report func(done int)) error {
	bpm, offset := st.Params()
	frame := image.NewRGBA(image.Rect(0, 0, opts.Width, opts.Height))
	rend := render.New()
	total := export.TotalFrames(dur, opts.FPS)
	last := time.Now()
	for i := 0; i < total; i++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		f, err := editor.FrameAt(tl, bpm, offset, dur, export.FrameTime(i, opts.FPS))
		if err != nil {
			return fmt.Errorf("フレーム %d の計算に失敗: %w", i, err)
		}
		rend.Draw(frame, images[f.ImageIndex], st.MaskEffects(f.Effect))
		if err := sess.WriteFrame(frame.Pix); err != nil {
			return err
		}
		if now := time.Now(); now.Sub(last) >= exportProgressTick || i == total-1 {
			report(i + 1)
			last = now
		}
	}
	return sess.Finish()
}

// abortExport は書き出しを止めて途中のファイルを削除する。goroutine の終了も待つ。
func (m *model) abortExport() {
	job := m.job
	if job == nil {
		return
	}
	m.exportGen++ // この書き出しの結果を捨てる
	job.cancel()
	job.sess.Abort() // ffmpeg を止め、途中のファイルを削除する
	<-job.done
	m.job = nil
}

// finishExport は書き出しの結果を画面に出す（UI のスレッド）。
func (m *model) finishExport(err error) {
	m.job = nil
	m.flow.Finish()
	if err != nil {
		m.exportFailed(err)
		return
	}
	log.Printf("書き出しました: %s", m.exportDest)
	m.exportResult, m.exportOK = fmt.Sprintf("保存しました：%s", m.exportDest), true
	m.exportChanged()
}

// exportFailed は失敗をログと画面に出す。ffmpeg が無いときは、インストール方法がわかるメッセージ（9.3）。
func (m *model) exportFailed(err error) {
	log.Printf("書き出しに失敗: %v", err)
	m.exportResult, m.exportOK = err.Error(), false
	m.exportChanged()
}

// closeExportResult は結果の表示を閉じる。
func (m *model) closeExportResult() {
	if m.exportResult == "" {
		return
	}
	m.exportResult = ""
	m.exportChanged()
}

// escape は Esc がダイアログのものかを返す（ダイアログ表示中の Esc はアプリを終了しない。9.1.1）。
func (m *model) escape() bool {
	switch {
	case m.exportResult != "":
		m.closeExportResult()
	case m.flow.Active():
		m.cancelExport()
	default:
		return false
	}
	return true
}

// bindExportKeys は E（書き出し）と、ダイアログの Y / N / Enter。
func (m *model) bindExportKeys() {
	ui.Shortcut(0, ui.KeyE, m.requestExport)
	for _, k := range []ui.Key{ui.KeyY, ui.KeyEnter} {
		ui.Shortcut(0, k, func() {
			if m.exportResult != "" {
				m.closeExportResult()
				return
			}
			m.answerExport(true)
		})
	}
	ui.Shortcut(0, ui.KeyN, func() { m.answerExport(false) })
}

// exportOverlay は上書き確認・書き出し中・結果のダイアログ。背景を暗くして画面を覆う。
func (m *model) exportOverlay() {
	ui.DynamicOn(func() int { return m.exportRev.Get() }, func(int) {
		switch {
		case m.exportResult != "":
			m.resultDialog()
		case m.flow.Phase() == editor.ExportConfirm:
			m.confirmDialog()
		case m.flow.Phase() == editor.ExportRunning:
			m.progressDialog()
		}
	})
}

func dialogButton(label string, accent bool, click func()) {
	st := ghostButton
	fg := ColorText
	if accent {
		st, fg = accentButton, ColorOnAccent
	}
	ui.ButtonBase().Label(label).Style(st).OnClick(click).Children(func() {
		ui.Text(label).Style(s.TextColor(fg), s.FontSize(FontSizeBody), s.FontWeight(WeightBold))
	})
}

func (m *model) confirmDialog() {
	ui.Column().Label("export-overlay").Style(overlayStyle).Children(func() {
		ui.Column().Label("confirm-dialog").Style(dialogCard).Children(func() {
			ui.Row().Style(s.Gap(SpaceM), s.Align(s.Center)).Children(func() {
				ui.Text("⚠").Label("warning-icon").Style(warnIcon)
				ui.Text(confirmTitle).Label("confirm-title").Style(dialogTitle)
			})
			ui.Text(filepath.Base(m.exportDest)).Label("confirm-file").Style(infoValue)
			ui.Text(confirmLossNote).Label("confirm-loss-note").Style(dialogMuted)
			ui.Text(confirmKeys).Label("confirm-keys").Style(dialogMuted)
			ui.Row().Style(buttonRow).Children(func() {
				dialogButton(confirmCancel, false, func() { m.answerExport(false) })
				dialogButton(confirmOverwrite, true, func() { m.answerExport(true) })
			})
		})
	})
}

func (m *model) progressDialog() {
	ui.Column().Label("export-overlay").Style(overlayStyle).Children(func() {
		ui.Column().Label("progress-dialog").Style(dialogCard).Children(func() {
			ui.Text(exportTitle).Label("progress-title").Style(dialogTitle)
			ui.Text(func() string {
				n, total := m.exportDone.Get(), m.exportTotal.Get()
				return fmt.Sprintf("%d / %d フレーム（%d%%）", n, total, percent(n, total))
			}).Label("progress-text").Style(infoValue)
			ui.ProgressBar(func() float64 {
				if total := m.exportTotal.Get(); total > 0 {
					return float64(m.exportDone.Get()) / float64(total)
				}
				return 0
			}).Label("progress-bar").Style(s.Height(8), s.Radius(4))
			m.infoRow("保存先", m.exportDest)
			m.infoRow("形式", exportFormatText)
			m.infoRow("解像度", fmt.Sprintf("%d×%d", export.DefaultWidth, export.DefaultHeight))
			m.infoRow("フレームレート", fmt.Sprintf("%d fps", export.DefaultFPS))
			ui.Text(exportCancelNote).Label("cancel-note").Style(dialogMuted)
			ui.Row().Style(buttonRow).Children(func() {
				dialogButton(confirmCancel, false, m.cancelExport)
			})
		})
	})
}

func (m *model) resultDialog() {
	title := resultFailTitle
	if m.exportOK {
		title = resultOKTitle
	}
	ui.Column().Label("export-overlay").Style(overlayStyle).Children(func() {
		ui.Column().Label("result-dialog").Style(dialogCard).Children(func() {
			ui.Text(title).Label("result-title").Style(dialogTitle)
			ui.Text(m.exportResult).Label("result-text").Style(dialogBody)
			ui.Row().Style(buttonRow).Children(func() {
				dialogButton(resultClose, true, m.closeExportResult)
			})
		})
	})
}

func (m *model) infoRow(key, value string) {
	ui.Row().Style(infoRow).Children(func() {
		ui.Text(key).Style(infoKey)
		ui.Text(value).Label("info-" + key).Style(infoValue)
	})
}

func percent(n, total int) int {
	if total <= 0 {
		return 0
	}
	return n * 100 / total
}

// fileExists は保存先に同名のファイルがあるか（os.Stat）。無ければ false。
func fileExists(path string) (bool, error) {
	_, err := os.Stat(path)
	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, os.ErrNotExist):
		return false, nil
	}
	return false, err
}
