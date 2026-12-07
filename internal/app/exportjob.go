package app

import (
	"errors"
	"fmt"
	"image"
	"log"
	"os"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/ebitenutil"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/o-ga09/mad-maker/internal/editor"
	"github.com/o-ga09/mad-maker/internal/export"
	"github.com/o-ga09/mad-maker/internal/render"
)

// exportBudget は 1 回の Update で書き出しに使う時間。残りは次の Update へ回し、画面を固めない。
const exportBudget = 8 * time.Millisecond

// exportJob は実行中の書き出し。フレームは純 Go の render で image.RGBA に描き、Ebitengine の描画は使わない。
type exportJob struct {
	sess      *export.Session
	opts      export.Options
	total     int
	next      int
	rend      *render.Renderer
	frame     *image.RGBA   // 描画先。フレームごとに再利用する
	srcs      []*image.RGBA // 素材の画像。使うときに 1 回だけ変換する
	finishing bool          // 全フレームを渡し、ffmpeg の終了待ち
	done      chan error
}

// source は index 番目の素材を描画用の *image.RGBA にして返す。変換は最初に使うときの 1 回だけ。
func (j *exportJob) source(m *Material, index int) *image.RGBA {
	if j.srcs == nil {
		j.srcs = make([]*image.RGBA, len(m.Sources))
	}
	if j.srcs[index] == nil {
		j.srcs[index] = render.ToRGBA(m.Sources[index])
	}
	return j.srcs[index]
}

func newExportJob(sess *export.Session, opts export.Options, duration time.Duration) *exportJob {
	return &exportJob{
		sess:  sess,
		opts:  opts,
		total: export.TotalFrames(duration, opts.FPS),
		rend:  render.New(),
		frame: image.NewRGBA(image.Rect(0, 0, opts.Width, opts.Height)),
		done:  make(chan error, 1),
	}
}

// step は予算の時間内で書き出しを進める。終わった（成功・失敗）ときは finished が true になる。
func (g *Game) stepExport() (finished bool, err error) {
	j := g.job
	if j.finishing {
		select {
		case err := <-j.done:
			return true, err
		default:
			return false, nil
		}
	}
	if len(g.mat.Sources) != len(g.mat.Images) {
		return true, errors.New("書き出し用の元画像がありません（Material.Sources）")
	}
	bpm, offset := g.state.Params()
	deadline := time.Now().Add(exportBudget)
	for j.next < j.total {
		// プレビューと同じ editor.FrameAt・シードを使う。
		f, err := editor.FrameAt(g.tl, bpm, offset, g.mat.Duration, export.FrameTime(j.next, j.opts.FPS))
		if err != nil {
			return true, fmt.Errorf("フレーム %d の計算に失敗: %w", j.next, err)
		}
		j.rend.Draw(j.frame, j.source(g.mat, f.ImageIndex), f.Effect)
		if err := j.sess.WriteFrame(j.frame.Pix); err != nil {
			return true, err
		}
		j.next++
		if time.Now().After(deadline) {
			return false, nil
		}
	}
	j.finishing = true
	go func() { j.done <- j.sess.Finish() }()
	return false, nil
}

// requestExport は E キーの処理。ffmpeg と保存先を確かめ、同名のファイルがあれば確認へ進む。
func (g *Game) requestExport() {
	g.exportMsg = ""
	if _, err := export.FindFFmpeg(); err != nil {
		log.Print(err)
		g.exportMsg = ExportFFmpegMissingText
		return
	}
	dest := export.OutputPath(g.state.AudioPath(), g.outPath)
	if err := export.DefaultOptions(g.state.AudioPath(), dest).Validate(); err != nil {
		log.Printf("書き出せません: %v", err)
		g.exportMsg = "Cannot export: invalid output path."
		return
	}
	_, err := os.Stat(dest)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		log.Printf("保存先を確認できません: %s: %v", dest, err)
		g.exportMsg = "Cannot export: failed to check the output path."
		return
	}
	g.applyExportAction(g.flow.Request(err == nil))
}

// updateExport は確認中の Y / N / Enter の処理と、書き出し中の進行。
func (g *Game) updateExport() {
	switch g.flow.Phase() {
	case editor.ExportConfirm:
		if inpututil.IsKeyJustPressed(ebiten.KeyY) || inpututil.IsKeyJustPressed(ebiten.KeyEnter) ||
			inpututil.IsKeyJustPressed(ebiten.KeyNumpadEnter) {
			g.applyExportAction(g.flow.Answer(true))
		} else if inpututil.IsKeyJustPressed(ebiten.KeyN) {
			g.applyExportAction(g.flow.Answer(false))
		}
	case editor.ExportRunning:
		g.progressExport()
	}
}

func (g *Game) applyExportAction(a editor.ExportAction) {
	switch a {
	case editor.ExportStart:
		g.startExport()
	case editor.ExportAbort:
		if g.job != nil {
			g.job.sess.Abort()
			g.job = nil
		}
		g.exportMsg = "Export canceled."
	}
}

func (g *Game) startExport() {
	if _, err := export.FindFFmpeg(); err != nil {
		g.failExport(err, ExportFFmpegMissingText)
		return
	}
	dest := export.OutputPath(g.state.AudioPath(), g.outPath)
	opts := export.DefaultOptions(g.state.AudioPath(), dest)
	sess, err := export.Start(opts)
	if err != nil {
		g.failExport(err, "Export failed to start. See the log.")
		return
	}
	// 書き出し中は音を止める。再生位置に依存せず、フレームの時刻から描く。
	g.mat.Player.Pause()
	g.playing = false
	g.job = newExportJob(sess, opts, g.mat.Duration)
	g.exportMsg = ""
}

func (g *Game) progressExport() {
	finished, err := g.stepExport()
	if err != nil {
		g.job.sess.Abort()
		g.job = nil
		g.failExport(err, "Export failed. See the log.")
		return
	}
	if finished {
		log.Printf("書き出しました: %s", g.job.opts.OutPath)
		g.job = nil
		g.flow.Finish()
		g.exportMsg = "Export finished."
	}
}

// failExport は書き出しの失敗をログと画面に出し、状態を待機へ戻す。
func (g *Game) failExport(err error, screenText string) {
	log.Printf("書き出しに失敗: %v", err)
	g.flow.Finish()
	g.exportMsg = screenText
}

// drawExportOverlay は上書き確認ダイアログと書き出しの進捗を画面内に描く。
func (g *Game) drawExportOverlay(screen *ebiten.Image) {
	var text string
	switch g.flow.Phase() {
	case editor.ExportConfirm:
		text = ExportConfirmText
	case editor.ExportRunning:
		if g.job != nil {
			text = ExportProgressText(g.job.next, g.job.total)
		}
	default:
		return
	}
	g.rend.dim(screen, 0.75)
	b := screen.Bounds()
	const charW, lineH = 6, 16 // ebitenutil.DebugPrint の文字の大きさ
	width := 0
	for _, l := range strings.Split(text, "\n") {
		width = max(width, len(l))
	}
	lines := strings.Count(text, "\n") + 1
	ebitenutil.DebugPrintAt(screen, text, (b.Dx()-width*charW)/2, (b.Dy()-lines*lineH)/2)
}

// Close は書き出し中なら中止して途中のファイルを削除する。アプリの終了時に呼ぶ。
func (g *Game) Close() {
	if g.job != nil {
		g.job.sess.Abort()
		g.job = nil
	}
}
