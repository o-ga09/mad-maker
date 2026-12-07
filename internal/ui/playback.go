package ui

import (
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/o-ga09/mad-maker/internal/editor"
)

// togglePlay は再生 / 一時停止（Space と再生ボタン）。曲の終わりまで再生し終えていたら、先頭から再生する。
func (m *model) togglePlay() {
	if m.tr == nil || m.state.Phase() != editor.PhasePreview || m.exportActive() {
		return
	}
	if m.playing.Peek() {
		m.pause()
		return
	}
	if m.ended {
		m.tr.Seek(0)
		m.ended = false
		m.setPos(0)
	}
	m.tr.Play()
	m.playing.Set(true)
	m.startFrameLoop()
}

func (m *model) pause() {
	if m.tr == nil {
		return
	}
	m.tr.Pause()
	m.playing.Set(false)
	m.setPos(m.tr.Position())
	m.repaintPreview()
}

// startFrameLoop は再生中、フレームごとに音声の再生位置を読み直す（フレーム数で時間を数えない。NFR-01）。
// 曲の終わりまで再生し終えたら、停止して曲の長さの位置に留める（ループしない。D-04）。
func (m *model) startFrameLoop() {
	ui.OnFrame(func(ui.Frame) bool {
		if m.tr == nil || !m.playing.Peek() {
			return false
		}
		pos := m.tr.Position()
		if !m.tr.Playing() || pos >= m.duration() {
			m.finishPlayback()
			return false
		}
		m.setPos(pos)
		m.repaintPreview()
		return true
	})
}

// finishPlayback は曲の終わりに達して再生を止める。
func (m *model) finishPlayback() {
	m.playing.Set(false)
	m.ended = true
	m.setPos(m.duration())
	m.repaintPreview()
}

// seekBy は 5 秒戻る・進む（← / →）。SeekTarget で [0, 曲の長さ] に収め、曲の終わりに達したら停止する（D-04）。
func (m *model) seekBy(delta time.Duration) {
	if m.tr == nil || m.state.Phase() != editor.PhasePreview || m.exportActive() {
		return
	}
	target, _ := editor.SeekTarget(m.tr.Position(), delta, m.duration())
	m.seekTo(target)
}

// seekTo は target（0〜曲の長さ）へ移る。曲の終わりに達したら停止する（D-04）。タイムラインのクリック / ドラッグ（D-10）もここを通る。
func (m *model) seekTo(target time.Duration) {
	if m.exportActive() {
		return
	}
	target = min(max(target, 0), m.duration())
	m.tr.Seek(target)
	m.setPos(target)
	if target >= m.duration() {
		m.tr.Pause()
		m.finishPlayback()
	} else {
		m.ended = false
	}
	m.repaintPreview()
}

// releasePlayback は再生を止めて手放す（素材を入れ替えるとき、ウィンドウを閉じるとき）。
func (m *model) releasePlayback() {
	if m.tr != nil {
		m.tr.Close()
		m.tr = nil
	}
	m.playing.Set(false)
	m.ended = false
	m.setPos(0)
	m.tl, m.frames = nil, nil
}

// prepareMaterial は読み込み済みの素材から、プレビューに必要なもの（再生・画像の ui.Bitmap・タイムライン）を 1 回だけ作る。
// 失敗したらエラーを返す。
func (m *model) prepareMaterial(mat *Material) error {
	m.releasePlayback()
	m.material = mat
	m.thumbs = make([]*ui.Bitmap, len(mat.Thumbs))
	for i, t := range mat.Thumbs {
		m.thumbs[i] = ui.NewBitmap(t)
	}
	// 全解像度の画像は Material.Images のものを ui.Bitmap が（コピーせずに）使う。
	m.frames = make([]*ui.Bitmap, len(mat.Images))
	for i, img := range mat.Images {
		m.frames[i] = ui.NewBitmap(img)
	}
	m.current = 0
	if mat.Audio != nil {
		m.tr = m.cfg.newTransport(mat.Audio)
	}
	return m.rebuildTimeline()
}

// setPos は表示する位置を更新し、その位置の画像とエフェクトを 1 回だけ計算する（描画と HUD が共有する）。
func (m *model) setPos(pos time.Duration) {
	m.pos.Set(pos)
	m.refreshFrame()
}

// refreshFrame は今の位置の画像とエフェクトを計算し直す。設定（タイムライン・エフェクトのオン / オフ）が変わったときも呼ぶ。
func (m *model) refreshFrame() {
	f, err := m.frameAt(m.pos.Peek())
	m.cur, m.curOK = f, err == nil
}
