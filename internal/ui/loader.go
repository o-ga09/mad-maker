package ui

import (
	"context"
	"errors"
	"fmt"
	"image"
	"path/filepath"
	"time"

	"github.com/o-ga09/mad-maker/internal/beat"
	"github.com/o-ga09/mad-maker/internal/editor"
	"github.com/o-ga09/mad-maker/internal/media"
	"github.com/o-ga09/mad-maker/internal/render"
)

// Stage は読み込みの段階。
type Stage int

// 読み込みの段階（表示の順）。
const (
	StageImages   Stage = iota // 画像のデコード
	StageAudio                 // 音楽のデコード
	StageAnalysis              // BPM と最初の拍の解析
)

// Progress は読み込みの進み具合。取れる値だけを持つ（解析の割合は取れないので持たない）。
type Progress struct {
	Stage Stage
	// Done と Total は StageImages のときの、デコード済みの枚数と全体の枚数。
	Done, Total int
	// AudioDuration は StageAnalysis に入ったときの曲の長さ。
	AudioDuration time.Duration
}

// Material は読み込み済みの素材。編集画面（後続の Issue）が使う。
type Material struct {
	// Images は元の画像。描画（プレビューと書き出し）が使う唯一の全解像度のコピーで、デコードしてすぐ *image.RGBA にし、
	// 元の image.Image は残さない。編集画面はこれから ui.Bitmap を作り、さらにコピーを持たないこと。
	Images []*image.RGBA
	// Thumbs は素材パネルのサムネイル（Images と同じ順）。読み込み時に 1 回だけ縮小して作る。
	Thumbs []*image.RGBA
	// Names は画像のファイルパス（Images と同じ順）。プレビューには名前だけを出す。
	Names []string
	Audio *media.Audio
	// Peaks は波形の表示用のデータ（1 秒あたり PeaksPerSecond 個の最大振幅）。読み込み時に 1 回だけ計算する。
	Peaks  []float32
	Detect editor.DetectResult
}

// LoadError は読み込みの失敗。Kind は画面に出す問題の種類で、Err の文言は画面に出す詳細（日本語）。
type LoadError struct {
	Kind editor.ProblemKind
	Err  error
}

func (e *LoadError) Error() string { return e.Err.Error() }
func (e *LoadError) Unwrap() error { return e.Err }

// LoadFunc は素材を読み込んで解析する。別 goroutine から呼ばれる。ctx が終わったら早めに戻る。
// 進み具合は report で知らせる（どの goroutine からでもよい）。BPM を検出できなくてもエラーにはせず、
// Material.Detect の Detected を false にして Err に理由を入れる。
type LoadFunc func(ctx context.Context, imagesDir, audioPath string, report func(Progress)) (*Material, error)

// DefaultLoad は media と beat で素材を読み込む。
func DefaultLoad(ctx context.Context, imagesDir, audioPath string, report func(Progress)) (*Material, error) {
	paths, err := media.ListImages(imagesDir)
	if err != nil {
		if errors.Is(err, media.ErrNoImages) {
			return nil, &LoadError{Kind: editor.ProblemNoImages, Err: fmt.Errorf("フォルダ「%s」に画像がありません", filepath.Base(imagesDir))}
		}
		return nil, &LoadError{Kind: editor.ProblemLoadFailed, Err: fmt.Errorf("フォルダ「%s」を読めません: %w", filepath.Base(imagesDir), err)}
	}
	report(Progress{Stage: StageImages, Total: len(paths)})
	imgs := make([]*image.RGBA, 0, len(paths))
	thumbs := make([]*image.RGBA, 0, len(paths))
	for i, p := range paths {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		img, err := media.Decode(p)
		if err != nil {
			return nil, &LoadError{Kind: editor.ProblemLoadFailed, Err: fmt.Errorf("画像「%s」を読み込めません（壊れている可能性があります）: %w", filepath.Base(p), err)}
		}
		rgba := render.ToRGBA(img)
		imgs = append(imgs, rgba)
		thumbs = append(thumbs, Thumbnail(rgba, ThumbSize))
		report(Progress{Stage: StageImages, Done: i + 1, Total: len(paths)})
	}

	report(Progress{Stage: StageAudio, Done: len(paths), Total: len(paths)})
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	a, err := media.DecodeAudio(audioPath)
	if err != nil {
		return nil, &LoadError{Kind: editor.ProblemLoadFailed, Err: fmt.Errorf("音楽「%s」を読み込めません（壊れているか、対応していない形式です）: %w", filepath.Base(audioPath), err)}
	}

	report(Progress{Stage: StageAnalysis, Done: len(paths), Total: len(paths), AudioDuration: a.Duration()})
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return &Material{Images: imgs, Thumbs: thumbs, Names: paths, Audio: a, Peaks: editor.Peaks(a.Samples, a.Channels, a.SampleRate, PeaksPerSecond), Detect: detect(a)}, nil
}

// detect は音楽から BPM とオフセットを検出する。cmd/mad-maker と同じ処理で、#45 で一本化する。
// beat.DetectBPM は ctx を見ないので、解析の途中では中止できない（終わるまで goroutine は残る）。
// MonoSamples は float32、DetectBPM は float64 なので変換する。
func detect(a *media.Audio) editor.DetectResult {
	mono := a.MonoSamples()
	samples := make([]float64, len(mono))
	for i, v := range mono {
		samples[i] = float64(v)
	}
	bpm, sec, err := beat.DetectBPM(samples, a.SampleRate)
	if err != nil {
		return editor.DetectResult{Err: err.Error()}
	}
	return editor.DetectResult{Detected: true, BPM: bpm, Offset: time.Duration(sec * float64(time.Second))}
}
