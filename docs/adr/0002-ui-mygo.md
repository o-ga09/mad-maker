# ADR 0002: UI を Ebitengine から MyGo へ移す

- ステータス：**採用**（2026-12-07。オーナーの指示により、この方針で #35〜#47 を実装した。採用の条件だった「書き出しの描画が 30ms/フレーム以下」は満たした。下の「実装後の結果」）
- 日付：2026-12-07
- 関連：Issue #33、ADR 0001（Web 版の方針）

このドキュメントは調査と方針決めだけを扱う。実装は、方針が決まったあとに別の Issue で行う。
事実には根拠（コードの場所、実行したコマンド、参照元）を付ける。根拠のない推測は「**推測**」と明記する。

## 背景

UI を Ebitengine から MyGo（`github.com/egoist/mygo`、MIT、純 Go・cgo なし）へ全面的に移したい。ビート検出（`internal/beat`）・タイムライン（`internal/timeline`）・エフェクト（`internal/effect`）・書き出し（`internal/export`）の Go のロジックは今のまま使う。画面デザインは Issue #33 の本文にある 4 画面（編集 / 素材待ち / 読み込み中・エラー / 書き出し中・上書き確認）を正とする。

現状の Ebitengine 依存は `internal/app`（ゲームループ・描画・入力）と `cmd/mad-maker/main.go` に集まっている。描画は `internal/app/render.go` の `renderer.draw`（黒で塗る → `ImageTransform` で拡大・平行移動して 1 枚描く → 白を `FlashAlpha` で重ねる）で、書き出しも同じ `renderer` を使って `ReadPixels` でフレームを取っている（`internal/app/exportjob.go`）。

## 1. 技術検証

### 検証の環境と限界

- 実行環境：go1.27.4 linux/amd64（Intel N95、4 コア）、MyGo **v1.0.0-beta.2**（2026-12-07 公開。`go list -m -versions` で確認）。
- 試作は作業用ディレクトリに書き、**コミットしていない**。`ui.NewTester`・`audio`・`ui.Bitmap` の API を実際に呼んだ結果を書く。
- この環境には **GTK 4 / Vulkan / PulseAudio / ALSA のデバイスがない**（`libpangocairo-1.0.so.0`・`libpulse-simple.so.0` が無く、ALSA はカードなし）。そのため、**実ウィンドウ・GPU 描画・実際の音声出力は検証できていない**。この部分は「未検証の事項」に回した。
- この環境は gcc と cgo がなく（`CGO_ENABLED=0`）、`go test -race` は実行できなかった（`-race requires cgo`）。

### 結果の一覧

| # | 項目 | 結果 | 使った API | 計測値・根拠 |
| --- | --- | --- | --- | --- |
| 1 | 1280×720 の画像を毎フレーム、拡大・平行移動・白の重ね合わせで描く | **描ける（CPU 描画で確認）。GPU での 60fps は未検証** | `ui.Box().Draw(func(p *ui.Painter, r ui.Rect))`、`p.Transform(ui.Scaling(..).Then(ui.Translation(..)), fn)`、`p.Image(bm, r, ui.Cover)`、`p.Fill(r, style.Color{.., A: 80}, 0)`、`ui.NewBitmap(*image.RGBA)`、`Bitmap.Update`、`Element.Repaint` | 画素値が計算と一致：赤 (200,40,40) の画像に白 α=80 を重ねた中心が (217,107,107)（期待値 200×175/255+80 = 217）、余白は (80,80,80)。フレームの記録（`tt.Frame()`）は 1 フレーム約 10µs・確保 0KB（`Bitmap.Update` に同じ `*image.RGBA` を渡すとコピーしない。`video.go` のドキュメントどおり）。**CPU ラスタライズ（`tt.Image()`）は 1 フレーム約 20ms（N95）で、1 回あたり約 7.2MB を確保**（毎回新しい `image.RGBA` を返すため） |
| 2 | 音楽を再生し再生位置を取得 | **できる。音ずれの精度は実デバイスで未検証** | `audio.OpenStream(io.ReadSeeker)`、`Player.Play / Pause / Seek / Position / Duration / Playing / Close`、`audio.Err()` | `Duration()`=20s。`Seek(5s)` 直後の `Position()`=5s、`Pause` 後は止まり `Playing()`=false。出力デバイスがない環境（null デバイスにフォールバック）で、`Position()` と実時間の差を 16ms 間隔・約 5 秒で 300 回測ると **−1.9ms〜+27ms**。ドキュメントは「`Position` は聞こえている位置で、出力の先読み分だけ遅らせる」としている（`docs/audio.md`）。実デバイスでの値は未測定 |
| 3 | mp3 / wav のデコード結果を `internal/beat` に渡す | **渡せる** | `audio.NewDecoder`（`Decoder.Read` が**インターリーブの float32**、`SampleRate`、`Channels`、`Len`）、`_ "github.com/egoist/mygo/audio/mp3"` | 120 BPM のクリック音（wav、44.1kHz、モノラル、20 秒）を `beat.DetectBPM` に渡すと **BPM=120.12、オフセット=0.006s**。mp3（MyGo のテストデータ `tone.mp3`）は 44.1kHz・2ch で全フレーム（25344）を読めた。**`DetectBPM` は `[]float64` を取るので、チャンネルの平均をとって float64 にする変換は必要**（現在の `media.Audio.MonoSamples` は int16 PCM からの変換で、そのまま流用はできない） |
| 4 | ウィンドウへのドロップでパスを受け取る | **ファイルのパスは受け取れる。フォルダが報告されるかは未検証** | `Element.OnFileDrop(func(files []string))`、`OnFileDragOver`、`mygo.Window.OnFileDrop`（要素が取らなかったファイルを受ける） | `ui.Tester.DropFiles` で `["/tmp/dir", "/tmp/a.mp3"]` を落とすとそのままのパスで届く。ただしテスターは OS を通らないので、**OS がフォルダを報告するか**は確かめられていない。ブラウザではパスがなく、`/mygo-drop/3/photo.png` のような MyGo 独自のパスに保存され、`os.Open`・`os.ReadDir` で読める（`docs/ui/browsers.md`） |
| 5 | フォルダ選択・ファイル選択のダイアログ | **API はある（追加ライブラリ不要）。起動して確認はできていない** | `mygo.Dialog.Open(mygo.OpenDialogOptions{Directory, Multiple, Filters, Title})`、`Dialog.Save`、`Dialog.Message` | `dialog.go` を読んで確認。呼び出しにはアプリのイベントループが要る（`needsApp`）。ブラウザではファイルダイアログは使えない（`docs/ui/browsers.md`「What does not」） |
| 6 | キーボードショートカット | **すべて受け取れる** | `ui.Shortcut(mods, key, fn)`、`ui.KeySpace / KeyLeft / KeyRight / KeyUp / KeyDown / KeyEscape / KeyEnter / KeyE / KeyY / KeyN`、`ui.Shift` | テスターで Space・←・→・↑・↓・Esc・Enter・E・Y・N と Shift+→ を送り、11 件すべてのコールバックが呼ばれた。修飾キーは完全一致で、`Shift+→` は `→` と別に登録できる |
| 7 | ウィンドウなしの画面テスト・CI | **できる。xvfb も GPU も要らなかった。`-race` は未検証** | `ui.NewTester(view, w, h)`、`tt.Frame / Key / DropFiles / Click / Find / Image`、`ui.Render(view, w, h, scale)` | この環境（`CGO_ENABLED=0`・ディスプレイなし・音声デバイスなし）で試作のテストが通った。1 テストあたり 0.01 秒程度。テスターの描画は CPU（`docs/ui/testing.md`）。ただし Linux に `libpangocairo-1.0.so.0` が無いと「text will not show」と警告が出る（文字の描画に使うとみられる。**推測**）。**CI の Linux に何を入れるか**は移行 Issue で確かめる |
| 8 | Go のバージョンと MyGo の安定度 | 下記 | — | 下記 |

### Go のバージョンと MyGo の安定度（項目 8）

- MyGo の `go.mod` は `go 1.27.3`。このリポジトリの `go.mod` は `go 1.27`。MyGo を `require` すると、`go` 行は **`go 1.27.3` 以上に上がる**（Go の仕様）。CI の Go のバージョンもそれ以上にする必要がある（`.github/` の変更なので `needs-human`）。
- 安定度：**1.0 の前（v1.0.0-beta.2）**。タグは v0.1.0（2026-09-27）から v0.11.1（2026-12-02）、v1.0.0-beta.1（2026-12-07）、beta.2（同日）と、約 2 か月半で約 100 個ある。`go get github.com/egoist/mygo@latest` が選ぶのは v0.11.1（プレリリースを除くため）。**API が変わりうる**（**推測**。0.x と beta の一般的な性質）ので、移行ではバージョンを固定し、更新は別 Issue にする。
- 依存の増え方（試作で `go list -deps` を確認）：`ui` と `audio`（wav）だけを使うと、MyGo のほかに `ebitengine/purego`、`go-text/typesetting`、`golang.org/x/image`、`golang.org/x/text` が入る。mp3 は `hajimehoshi/go-mp3`（現在も Ebitengine 経由で間接依存。同じ v0.3.4）。MyGo 本体の `go.mod` には `go-aac`（**LGPL**）などもあるが、**`audio/aac` を import しなければリンクされない**。AAC は使わない。
- バイナリの大きさ（`ui` と `audio` を import しただけの試作）：linux/amd64 で約 12.9MB、js/wasm で約 11.9MB（ADR 0001 の Ebitengine 版 wasm は約 17MB）。
- ライセンス：MyGo は MIT（`LICENSE` で確認）。
- **NFR-06（依存の最小化）への影響**：「外部依存は Ebitengine のみ」が、「外部依存は MyGo のみ（その推移的依存を含む）」に変わる。ファイル選択ダイアログは MyGo が持つので、追加ライブラリは要らない。依存の追加は `needs-human`（CLAUDE.md）。

## 2. 論点：プレビューと書き出しの見た目の一致（NFR-02）

現状はプレビューも書き出しも同じ `renderer.draw` を通るので、一致は構造で保証されている。MyGo に移すと、プレビューは MyGo の描画（GPU）になり、書き出しは ffmpeg に流す `[]byte`（RGBA）が要るので、どこで描くかを決める必要がある。

計測値（N95、1280×720、拡大・平行移動・白の重ね合わせ）：

- 純 Go（`golang.org/x/image/draw` の `BiLinear.Transform` + `draw.Draw`）：**約 101ms/フレーム、確保 0**。60fps（16.7ms）には届かない。
- MyGo の CPU ラスタライズ（`tt.Image()`）：約 20ms/フレーム。ただし 1 回あたり約 7.2MB を確保し、テスト用の API（`Tester`）である。
- 3 分・30fps の書き出し（5400 フレーム）の描画だけで、前者は約 9 分、後者は約 2 分（計算値。ffmpeg のエンコード時間は別）。

| 観点 | A. 純 Go の描画を共有（プレビューは `Bitmap.Update` で表示） | B. プレビューは MyGo の描画、書き出しは純 Go の描画。計算を共有してピクセル比較で守る | C. 書き出しも MyGo の CPU 描画（`ui.Render` など） |
| --- | --- | --- | --- |
| 一致の保証 | 同じコードなので**構造的に一致** | 計算（`FitRect` / `ImageTransform`）は共通。補間の違いで画素が少しずれる。**テストで許容差を決めて守る** | GPU と CPU の描画の違いは残る（**推測**）。同じ描画コードだが経路が違う |
| プレビューの速度 | 計測した範囲では **60fps に届かない**（101ms）。自作の高速な描画に置き換えれば改善しうるが、未計測（**推測**） | MyGo の GPU 描画。1 フレームの記録は約 10µs・確保 0（上の表 #1）。GPU 上の実測は未検証 | B と同じ |
| 書き出しの速度 | プレビューと同じ。遅い | 純 Go の描画を最適化して、目標（下記）に届くかは**推測**（未計測）。`x/image` の汎用実装は 101ms/フレーム | 約 20ms/フレームだが、UI のエンジンが書き出しに入る |
| テスト容易性（NFR-05） | 高い（UI に依存しない） | 高い（`internal/render` は UI に依存しない。比較には `ui.Render` を使う） | 低い（書き出しのテストに UI が要る） |
| 実装コスト | 描画の自作が必須（性能のため） | 純 Go の描画（Ebitengine 版の `renderer.draw` の移植）+ 比較テスト | 小さい |

**推奨：B。**

- プレビューは MyGo の `Painter`（`Transform` + `Image` + `Fill`）で描き、書き出しは `internal/render` の純 Go で描く。**配置・変換の計算は `FitRect` / `ImageTransform` / `effect.State` を両方が使う**。計算を 1 か所にして、描画の差は補間の違いだけに閉じ込める。
- 一致は、**同じ入力（画像・`effect.State`）から `internal/render` と MyGo の CPU 描画（`ui.Render`）の両方で 1 フレームを作り、画素を比較するテスト**で守る。許容差（チャンネルごとの最大差と、超えてよい画素の割合）は実装 Issue で、実測して決める（**推測**：補間の違いで数値が数段階ずれる程度）。GPU 描画との差は CI で測れないので、手元での目視確認を DoD に加える。
- A は性能の裏付けがない（101ms）ため採らない。C は書き出しのテストに UI が入るので採らない。
- **B の前提は推測**：「純 Go の描画を最適化すれば書き出しに足りる」は未計測。根拠は、現状の 101ms が `x/image/draw` の汎用実装（任意の変換・補間・アルファ合成）での値で、拡大・平行移動・白の重ね合わせに絞った専用のループなら短くなりうる、という見込みだけ。
- **目標**：書き出しの描画を **30ms/フレーム以下**（N95・1280×720。3 分・30fps で約 2.7 分以内。C の約 20ms に近い水準）にする。
- **確認作業**：次の Issue 案 2 の完了条件に入れる。専用ループの試作を同じ条件（N95、1280×720）で計測し、30ms 以下になることを確かめてから `internal/render` を採用する。
- **撤回条件**：計測しても目標に届かないときは、B を撤回する。代替は C に寄せる（書き出しの描画に MyGo の CPU 描画を使う。約 20ms。テストに UI が入るコストは受け入れる）。A は 101ms で届かないので代替にならない。

## 3. パッケージ構成の案

| パッケージ | 役割 | 依存 |
| --- | --- | --- |
| `internal/beat`、`internal/timeline`、`internal/effect`、`internal/export` | 変更なし | MyGo に依存しない |
| `internal/media` | 素材の読み込み。**現状の `internal/media/audio.go` は Ebitengine の `audio/mp3` と `audio/wav`（`DecodeWithSampleRate` による 44.1k/48kHz への再サンプリングを含む）を import しており、`cmd/mad-maker/main.go` も `audio.NewContext` を使う**（コードで確認）。Ebitengine を外すには、デコードと `MonoSamples`（int16 PCM → モノラル float32）の置き換えが必要で、これが済まないと「外部依存は MyGo のみ」（NFR-06）は成り立たない。**置き換え先（提案）：MyGo の `audio.NewDecoder`（mp3 は `audio/mp3` を blank import）に切り替える**。デコーダーはインターリーブの float32 を返す（上の表 #3 で確認）ので、`MonoSamples` はチャンネル平均をとって `[]float64` を返す形にする。再サンプリング（現行は 48kHz に統一）が `audio.NewDecoder` にあるかは**未確認**。なければ、`audio.OpenStream` が元のレートのまま再生できるか確かめ、できなければ線形補間などの自前変換を `media` に置く。それも難しければ、`go-mp3` と WAV の自前デコードに戻す（依存は go-mp3 のみ） | 標準ライブラリ、MyGo の `audio`（置き換え後） |
| `internal/editor`（新規） | 現在の `internal/app` のうち **Ebitengine に依存しない部分**：`State`（状態機械）、`ClassifyDrop`、`FrameAt`、`SeekTarget`、`HUDText`、`FitRect`、`ImageTransform`、書き出しの状態遷移（`exportflow.go`）。MyGo の型を import しない | `beat`、`timeline`、`effect` |
| `internal/render`（新規） | 純 Go の描画：`image.RGBA` へ 1 フレームを描く（`renderer.draw` の移植）。書き出しが使う | `editor`（計算）、標準ライブラリ、`x/image/draw`（**推測**：自作に置き換える可能性あり） |
| `internal/ui`（新規） | MyGo の画面（4 画面）、`audio.Player` と `ui.Bitmap` の橋渡し、ダイアログ、ショートカット。**MyGo に依存するのはここだけ** | MyGo、`editor` |
| `cmd/mad-maker` | 起動。`mygo.App.Run` | `internal/ui` |

`internal/app` は、移行が終わったら削除する（大量削除なので `needs-human`）。それまでは Ebitengine 版が動く状態を保ち、**画面ごとに 1 Issue 1 PR で移す**（CLAUDE.md の「1 PR = 1 Issue」）。

## 4. Web 版（ADR 0001）への影響

事実：MyGo のネイティブ UI は js/wasm に対応している。`GOOS=js GOARCH=wasm go build` が、`ui` と `audio` を import した試作で成功した（11.9MB）。ブラウザ向けの機能は `docs/ui/browsers.md` に書かれている（ドロップ、ダイアログの代替、描画は WebGL 2 または 2D キャンバス）。

ADR 0001 のうち、**無効になる記述**：

| ADR 0001 の記述 | 影響 |
| --- | --- |
| 背景：音声は `audio.NewContext` と `NewPlayerFromBytes`（Ebitengine） | MyGo の `audio`（ブラウザでも動く。`docs/audio.md`）に置き換わる |
| 1 章 #5：`ebiten.AbsPather`、`DroppedFiles` | MyGo の `OnFileDrop` に置き換わる。ブラウザでは `/mygo-drop/...` のパスで `os.Open` / `os.ReadDir` が使える。**デスクトップと同じパス前提のコードがブラウザでも動く可能性があり、`media` の入口を `io.Reader` に分ける Issue（次の Issue 案 1）の優先度が下がりうる**（**推測**。フォルダのドロップが読めるかは未検証） |
| 1 章 #6：`ebiten.SetWindow*` | 無効（`mygo.NewWindow` に置き換わる） |
| 2 章 A：Ebitengine の `DroppedFiles` | 無効。MyGo の `OnFileDrop` が相当する。選択ダイアログ（B：`<input type="file">`）は、MyGo の `Dialog.Open` がブラウザで使えないため**引き続き必要** |
| 3 章末尾：`document.querySelector("canvas")` と `captureStream`、Ebitengine の `audio` が出力先を公開しない | 前提が変わる。MyGo のキャンバスの取り方と、`audio` の出力を `MediaStreamDestination` へ流せるかは**未検証**。MediaRecorder（第 1 段階）の前に調べ直す |
| 5 章：wasm は約 17MB | 試作では約 11.9MB（`ui` と `audio` のみ。実アプリでは増える。**推測**） |

**変わらない記述**：ffmpeg が使えない（`os/exec`）ことと書き出しの選択肢（MediaRecorder / ffmpeg.wasm / WebCodecs）、ライセンスの決定、ビルドタグ（`js && wasm` と `!js`）の方針、配布（GitHub Pages）。`internal/export` が `!js` に閉じるのも変わらない。

## 5. 決定（提案）と次の Issue 案

| 論点 | 提案 |
| --- | --- |
| UI | Ebitengine から MyGo（v1.0.0-beta.2 を固定）へ移す。MyGo に依存するのは `internal/ui` だけにする |
| 見た目の一致（NFR-02） | B：プレビューは MyGo、書き出しは `internal/render`（純 Go）。計算は共有し、`ui.Render` との画素比較テストで守る |
| パッケージ | `internal/editor`（状態・計算）、`internal/render`（純 Go 描画）、`internal/ui`（MyGo の画面） |
| 音声 | 再生は MyGo の `audio.OpenStream` / `Player.Position`、デコード（BPM 検出用）は MyGo の `audio.NewDecoder` に置き換える（現行は Ebitengine の `audio/mp3`・`audio/wav` に依存。3 章）。再サンプリングの要否は未確認。実デバイスで音ずれを測ってから確定する |
| 依存 | MyGo の追加は `needs-human`。`go.mod` の `go` 行が 1.27.3 以上になる |

次の Issue 案（人間が優先度を決める）：

1. `internal/editor` を作り、`internal/app` の Ebitengine 非依存部分を移す（リファクタ。テストで守れる）
2. `internal/render`（純 Go 描画）と、`ui.Render` との画素比較テスト。書き出しを `render` に切り替える
3. MyGo の導入（`go.mod`、`go` 行、CI の Go のバージョン・Linux の依存。`needs-human`）と、素材待ち画面
4. 編集画面（プレビュー再生・シーク・ショートカット）。ここで**実デバイスの音ずれと GPU の 60fps を実測**する
5. 読み込み中・エラー画面、書き出し中・上書き確認の画面
6. `internal/app` と Ebitengine の削除（大量削除。`needs-human`）
7. ADR 0001 の更新（Web 版の前提の修正）
8. `internal/media` のデコードを Ebitengine の `audio/mp3`・`audio/wav` から MyGo の `audio.NewDecoder` へ移す（再サンプリングの要否を確かめる。`MonoSamples` の変換を直す。案 3 または 4 と同じ時期）
9. `CLAUDE.md`（9 行目「MVP：Go + Ebitengine」、39 行目「Ebitengine 依存は薄い層に」）と `docs/requirements/03-specification.md`（`internal/app` の説明、デコードは Ebitengine の `audio/mp3`・`audio/wav` という記述など）の Ebitengine 前提を更新する（案 6・7 と一緒に。`CLAUDE.md` の変更は人間の確認が要る）

## 実装後の結果（#35〜#47、2026-12-07）

「未検証の事項」（下の表。調査時点のもの）の、実装後の結果。

| 項目 | 結果 |
| --- | --- |
| 書き出しの描画時間（採用の条件：30ms/フレーム以下） | **満たした**。純 Go の `internal/render` は、1280×720 で約 14〜15ms/フレーム（Intel N95、確保 0）。ADR 時点の汎用実装（約 101ms）より速い（#36） |
| プレビューの 1 フレーム | `Tester` 上で約 35〜40µs、約 5KB/29 allocs（主に MyGo の文字のレイアウト。画像のデコード・コピーなし。#42）。**実 GPU 上の描画時間は未測定** |
| 音声の再生位置の精度（NFR-01） | 再生位置は `audio.Player.Position` を基準にしている。**実デバイスでの音ずれは未測定**（null デバイスでは −1.9〜+27ms のまま） |
| OS のドロップでフォルダが報告されるか | **未確認**。報告されない OS 向けに、カードのクリックで選択ダイアログ（`mygo.Dialog.Open`）を実装した（#39） |
| `Dialog.Open` の実機での動作 | **未確認**（実装とテスト用の差し替えまで） |
| CI（Linux）で `go test -race ./...` | **通る**。apt の開発パッケージも xvfb も不要で、CI は MyGo 版に合わせて更新した（#46）。テスターの `text will not show` 警告は、ローカルの環境（`libpangocairo` なし）で出るもので、テストの結果には影響しない |
| GPU 描画と CPU 描画（`internal/render`）の画素の差 | CPU 描画（`Tester.Image`）とは、拡大・縮小（2560×1440、4000×3000 の縞）・ズーム・シェイク・フラッシュで一致（最大差 0〜1。余白のある構図は縁の画素のみ差が出る。#58〜#60）。**GPU との差は未測定**。MyGo の GPU 描画は、小さく縮めた画像を「半分ずつ縮めたコピー」から描くので、縮小の見た目は書き出しと差が出うる。実機で測り、許容を超えるなら `internal/render` に縮小の前処理を入れる |
| MyGo のバージョン | v1.0.0-beta.2 に固定。更新は別 Issue で行う（`go.mod` の `go` 行は 1.27.3） |
| 日本語など実フォント・IME | **未確認**（テスターは文字を描けない環境で実行した） |
| ブラウザ（js/wasm）での実行 | 未確認。ビルドが通ることだけを確認した（ADR 0001 の更新と Web 版の Issue で扱う） |
| 実際の ffmpeg・実ウィンドウ・実音声での通し | 未確認（開発環境にない）。実機での確認は、オーナーが `go run ./cmd/mad-maker` で後追いする（#45） |

## 未検証の事項（調査時点）

| 項目 | 理由 | どこで確かめるか |
| --- | --- | --- |
| 実ウィンドウ・GPU 上での 60fps、1 フレームの時間とメモリ確保 | この環境に GTK 4 / Vulkan がない。CPU ラスタライズと「フレームの記録」だけ計測した | 次の Issue 案 4（編集画面） |
| 実際の音声出力での `Player.Position` の精度（NFR-01 の音ずれ） | 出力デバイスがなく、null デバイスでの値（−1.9〜+27ms）しかない | 次の Issue 案 4。映像のビート切り替えと音を実機で確認する |
| OS のドロップでフォルダが報告されるか（Linux・macOS・Windows・ブラウザ） | テスターは OS を通らない | 次の Issue 案 3（素材待ち画面）。報告されない OS があれば、フォルダ選択ダイアログで補う |
| `Dialog.Open` の実機での動作（フォルダ・複数ファイル・フィルタ） | アプリのイベントループが要る。GTK 4 がない | 次の Issue 案 3 |
| CI（Linux）で `go test -race ./...` が通るか。必要な共有ライブラリ（`libpangocairo` など）と `xvfb` の要否 | この環境は gcc と cgo がなく `-race` を実行できない。テスターの警告（text will not show）が CI でテストの結果に影響するかも不明 | 次の Issue 案 3（CI の変更とあわせて） |
| ブラウザ（js/wasm）での実行（描画・音声・ドロップ・MediaRecorder との組み合わせ） | ビルドの成功だけを確認した | ADR 0001 の更新（次の Issue 案 7）と Web 版の Issue |
| GPU 描画と CPU 描画（`internal/render`）の画素の差の大きさ | GPU で描けていない | 次の Issue 案 2 と 4（許容差を実測して決める） |
| MyGo のバージョン更新による API の変更 | beta で、短い期間にタグが多い | 導入後は固定し、更新は別 Issue で行う |
| 日本語など実フォントの描画・入力（IME） | テスターは文字を描けない環境で実行した | 次の Issue 案 3 |
