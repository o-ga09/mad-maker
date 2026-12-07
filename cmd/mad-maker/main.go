// mad-maker は画像と音楽から MAD 動画を作るデスクトップアプリ。
package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/audio"

	"github.com/o-ga09/mad-maker/internal/app"
	"github.com/o-ga09/mad-maker/internal/beat"
	"github.com/o-ga09/mad-maker/internal/media"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	imagesDir := flag.String("images", "", "画像フォルダ（省略時はウィンドウへドロップ）")
	audioPath := flag.String("audio", "", "音楽ファイル（mp3 / wav。省略時はウィンドウへドロップ）")
	bpmFlag := flag.Float64("bpm", 0, "BPM（省略時は自動検出）。指定すると BPM は手動指定になる")
	beatsPerSwitch := flag.Int("switch", 1, "何拍ごとに画像を切り替えるか（1 / 2 / 4）")
	outPath := flag.String("out", "", "mp4 の書き出し先（省略時は音楽ファイルと同じフォルダの <音楽ファイル名>_mad.mp4）")
	flag.Parse()
	if !app.ValidBeatsPerSwitch(*beatsPerSwitch) {
		return fmt.Errorf("-switch は 1 / 2 / 4 のいずれかを指定してください: %d", *beatsPerSwitch)
	}
	if *bpmFlag > 0 && !app.ValidBPM(*bpmFlag) {
		return fmt.Errorf("-bpm は %.0f〜%.0f の範囲で指定してください: %v", app.MinBPM, app.MaxBPM, *bpmFlag)
	}

	// audio.Context は 1 プロセスに 1 つしか作れないので、読み込みをまたいで使い回す。
	actx := audio.NewContext(media.SampleRate48000)
	game, err := app.NewGame(app.Options{
		Loader: func(imagesDir, audioPath string) (*app.Material, error) {
			return load(actx, imagesDir, audioPath)
		},
		OutPath: *outPath,
		Init:    app.StateInit{ImagesDir: *imagesDir, AudioPath: *audioPath, BPM: *bpmFlag, BeatsPerSwitch: *beatsPerSwitch},
	})
	if err != nil {
		return fmt.Errorf("アプリの初期化に失敗: %w", err)
	}
	ebiten.SetWindowSize(app.WindowWidth, app.WindowHeight)
	ebiten.SetWindowTitle(app.WindowTitle)
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	defer game.Close() // ウィンドウを閉じたときも、書き出し中なら中止して途中のファイルを消す
	if err := ebiten.RunGame(game); err != nil {
		return fmt.Errorf("アプリの実行に失敗: %w", err)
	}
	return nil
}

// load は素材を読み込み、プレビューに必要な素材を組み立てる。BPM の自動検出に失敗してもエラーにはしない。
func load(actx *audio.Context, imagesDir, audioPath string) (*app.Material, error) {
	imgs, err := media.LoadImages(imagesDir)
	if err != nil {
		return nil, fmt.Errorf("画像の読み込みに失敗: %w", err)
	}
	if len(imgs) == 0 {
		return nil, fmt.Errorf("画像がありません: %s: %w", imagesDir, media.ErrNoImages)
	}
	images := make([]*ebiten.Image, len(imgs))
	for i, img := range imgs {
		images[i] = ebiten.NewImageFromImage(img)
	}

	a, err := media.DecodeAudio(audioPath)
	if err != nil {
		return nil, fmt.Errorf("音楽の読み込みに失敗: %w", err)
	}
	return &app.Material{
		Images:   images,
		Sources:  imgs,
		Player:   actx.NewPlayerFromBytes(a.PCM(media.SampleRate48000)),
		Duration: a.Duration(),
		Detect:   detect(a),
	}, nil
}

// detect は音楽から BPM とオフセットを検出する。MonoSamples は float32、DetectBPM は float64 なので変換する。
func detect(a *media.Audio) app.DetectResult {
	mono := a.MonoSamples()
	samples := make([]float64, len(mono))
	for i, v := range mono {
		samples[i] = float64(v)
	}
	bpm, sec, err := beat.DetectBPM(samples, a.SampleRate)
	if err != nil {
		return app.DetectResult{Err: err.Error()}
	}
	return app.DetectResult{Detected: true, BPM: bpm, Offset: time.Duration(sec * float64(time.Second))}
}
