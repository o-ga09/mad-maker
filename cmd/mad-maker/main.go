// mad-maker は画像と音楽から MAD 動画を作るデスクトップアプリ。
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/audio"

	"github.com/o-ga09/mad-maker/internal/app"
	"github.com/o-ga09/mad-maker/internal/beat"
	"github.com/o-ga09/mad-maker/internal/media"
	"github.com/o-ga09/mad-maker/internal/timeline"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	imagesDir := flag.String("images", "", "画像フォルダ")
	audioPath := flag.String("audio", "", "音楽ファイル（mp3 / wav）")
	bpmFlag := flag.Float64("bpm", 0, "BPM（省略時は自動検出）。指定するとオフセットは 0")
	beatsPerSwitch := flag.Int("switch", 1, "何拍ごとに画像を切り替えるか")
	flag.Parse()
	if *imagesDir == "" || *audioPath == "" {
		return errors.New("使い方: mad-maker -images <フォルダ> -audio <ファイル> [-bpm <数値>]")
	}

	cfg, err := load(*imagesDir, *audioPath, *bpmFlag, *beatsPerSwitch)
	if err != nil {
		return err
	}
	game, err := app.NewGame(cfg)
	if err != nil {
		return fmt.Errorf("アプリの初期化に失敗: %w", err)
	}
	ebiten.SetWindowSize(app.WindowWidth, app.WindowHeight)
	ebiten.SetWindowTitle(app.WindowTitle)
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	if err := ebiten.RunGame(game); err != nil {
		return fmt.Errorf("アプリの実行に失敗: %w", err)
	}
	return nil
}

// load は素材を読み込み、プレビューに必要な設定を組み立てる。
func load(imagesDir, audioPath string, bpm float64, beatsPerSwitch int) (app.Config, error) {
	imgs, err := media.LoadImages(imagesDir)
	if err != nil {
		return app.Config{}, fmt.Errorf("画像の読み込みに失敗: %w", err)
	}
	if len(imgs) == 0 {
		return app.Config{}, fmt.Errorf("画像がありません: %s", imagesDir)
	}
	images := make([]*ebiten.Image, len(imgs))
	for i, img := range imgs {
		images[i] = ebiten.NewImageFromImage(img)
	}

	a, err := media.DecodeAudio(audioPath, media.SampleRate48000)
	if err != nil {
		return app.Config{}, fmt.Errorf("音楽の読み込みに失敗: %w", err)
	}

	var offset time.Duration
	if bpm <= 0 {
		bpm, offset, err = detect(a)
		if err != nil {
			return app.Config{}, err
		}
	}
	if _, err := beat.Interval(bpm); err != nil {
		return app.Config{}, fmt.Errorf("-bpm が不正です: %w", err)
	}

	dur := a.Duration()
	tl, err := timeline.New(timeline.Params{
		BPM: bpm, Offset: offset, Duration: dur,
		ImageCount: len(images), BeatsPerSwitch: beatsPerSwitch,
	})
	if err != nil {
		return app.Config{}, fmt.Errorf("タイムラインの作成に失敗: %w", err)
	}

	player := audio.NewContext(a.SampleRate).NewPlayerFromBytes(a.PCM)
	return app.Config{Images: images, Player: player, Timeline: tl, BPM: bpm, Offset: offset, Duration: dur}, nil
}

// detect は音楽から BPM とオフセットを検出する。MonoSamples は float32、DetectBPM は float64 なので変換する。
func detect(a *media.Audio) (bpm float64, offset time.Duration, err error) {
	mono := a.MonoSamples()
	samples := make([]float64, len(mono))
	for i, v := range mono {
		samples[i] = float64(v)
	}
	bpm, sec, err := beat.DetectBPM(samples, a.SampleRate)
	if err != nil {
		return 0, 0, fmt.Errorf("BPM を検出できませんでした。-bpm で指定してください: %w", err)
	}
	return bpm, time.Duration(sec * float64(time.Second)), nil
}
