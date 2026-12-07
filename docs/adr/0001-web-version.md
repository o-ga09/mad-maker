# ADR 0001: Web 版（WebAssembly）の方針

- ステータス：提案（オーナーのレビュー待ち）。ただし、ライセンスの論点（GPL コアの可否・公開の可否）は 2026-12-02 にオーナーが決定済み（3 章の「ライセンスの決定」）
- 日付：2026-12-02
- 注記（2026-12-07）：UI は [ADR 0002](0002-ui-mygo.md) で Ebitengine から MyGo に置き換わった（Ebitengine 版は #45 で削除）。**以下の Ebitengine 前提の記述（背景の `audio.NewContext`・`NewPlayerFromBytes`、1 章の #5・#6、2 章の A「Ebitengine の `DroppedFiles`」、3 章末尾の canvas / `captureStream` と Ebitengine の `audio`、5 章の wasm の大きさ）は、調査時点のもので、現在は無効**。置き換わる内容は ADR 0002 の 4 章。素材の読み込み・書き出し・ライセンスの論点は有効
- 関連：Issue #11、#10（MVP の完成）

このドキュメントは調査と方針決めだけを扱う。実装は、方針が決まったあとに別の Issue で行う。
事実には根拠（コードの場所、実行したコマンド、参照元）を付ける。根拠のない推測は「**推測**」と明記する。

## 背景

MVP は Go + Ebitengine のデスクトップアプリで、次の前提で作られている。

- 素材はフォルダと音楽ファイルの**パス**で受け取る（`-images` / `-audio` フラグ、ドロップされたパス）。
- 書き出しは外部コマンドの `ffmpeg` を `os/exec` で起動し、標準入力へ raw RGBA を流す（`internal/export/export.go`）。
- 音声は `audio.NewContext` と `NewPlayerFromBytes` で再生する（`cmd/mad-maker/main.go`）。

ブラウザにはローカルのファイルパスも外部コマンドもない。Web 版ではこの 2 点（素材の受け取りと書き出し）を作り直す必要がある。

## 1. `GOOS=js GOARCH=wasm go build ./cmd/mad-maker` の結果

実行環境：go1.27.0 linux/amd64、Ebitengine v2.10.6。

| コマンド | 結果 |
| --- | --- |
| `GOOS=js GOARCH=wasm go build -o /tmp/mm.wasm ./cmd/mad-maker` | **成功**（終了コード 0、約 17MB。最適化・圧縮なし） |
| `GOOS=js GOARCH=wasm go vet ./...` | 成功 |

**コンパイルは通る。ただし、実行時には動かない箇所がある。** Go は `os` や `os/exec` を js/wasm でもコンパイルできるが、ブラウザには対応する実体がないためである。通らない箇所を次に一覧にする。

| # | 場所 | 内容 | 実行時の影響 | 根拠 |
| --- | --- | --- | --- | --- |
| 1 | `internal/export/export.go`（`FindFFmpeg` / `Start`） | `exec.LookPath("ffmpeg")`、`exec.Command`、`StdinPipe` で ffmpeg を起動する | ブラウザにプロセスはない。`FindFFmpeg` が常に失敗し、E キーで書き出しできない | ブラウザに外部プロセスがないこと。js/wasm の標準ライブラリは Node.js 向けの `fs` を前提にしていることを `src/syscall/fs_js.go` で確認 |
| 2 | `internal/app/exportjob.go` の `requestExport`（`os.Stat(dest)`）と `internal/export/export.go`（`os.Remove`、`filepath.Abs`） | 保存先をファイルシステムのパスで扱い、同名ファイルの確認や削除をする | ブラウザには保存先のパスがない。上書き確認は意味を持たず、ダウンロードに置き換える | 同上 |
| 3 | `internal/media/media.go`（`ListImages`、`LoadImages`） | `os.ReadDir(dir)` と `os.OpenRoot(...)` でフォルダを列挙して開く | ブラウザには実ファイルシステムがなく、`syscall/fs_js.go` は Node.js の `fs` を使う。ブラウザではフォルダの列挙も画像の読み込みもできない | `src/syscall/fs_js.go` の `js.Global().Get("fs")` |
| 4 | `internal/media/audio.go`（`DecodeAudio`） | `os.OpenRoot` で音楽ファイルを開く | 同上。デコード自体（`audio/mp3`、`audio/wav`）は純 Go なので流用できる | 同上 |
| 5 | `internal/app/game.go`（`handleDrops`）と `internal/app/state.go`（`ClassifyDrop`） | `ebiten.AbsPather` で絶対パスを取り、`ClassifyDrop` が拡張子とフォルダかどうかで種類を判定する | ブラウザでは `AbsPath` が使えない（ドキュメントは「デスクトップのみ」としている）。名前だけで `fs.FS` から開く形に変える必要がある | `ebiten.DroppedFiles` のドキュメント（`run.go`）。js 版は `internal/ui/ui_js.go` の `appendDroppedFiles` |
| 6 | `cmd/mad-maker/main.go`（`flag`、`os.Exit`、`ebiten.SetWindow*`） | コマンドライン引数、ウィンドウ設定、プロセス終了 | ブラウザには引数がない。`SetWindow*` は web では何もしない（**推測**。Ebitengine の仕様から。未検証）。`-images` / `-audio` / `-out` は使えない | — |
| 7 | `internal/app/screen.go` の文言 | 「ウィンドウへフォルダをドロップ」などの案内文 | 動くが、Web 版では「ファイルを選択」を併記する必要がある | — |

補足：

- 上の #1〜#5 は、ビルドで検出されないので、**実行して初めてわかる**。Web 版を作るときは、ビルドタグで分けて、コンパイル時に取りこぼしを検出できるようにしたい（論点 3）。
- ビート検出（`internal/beat`）、タイムライン（`internal/timeline`）、エフェクト（`internal/effect`）は `os` に依存していない。そのまま共有できる。**推測**：`grep` の結果が根拠で、wasm 上でのテストは未実施。
- 音声の再生は Ebitengine の `audio` が Web Audio を使う（`oto` に `driver_js.go` があることを確認）。ブラウザの自動再生ポリシーにより、最初のユーザー操作の後でないと音が出ない可能性がある（**推測**。一般的なブラウザの挙動）。

## 2. 論点 1：素材の読み込み

ブラウザではフォルダのパスを使えない。ユーザーの選択またはドロップを `fs.FS` や `io.Reader` として受け取る。

| 選択肢 | 内容 | 長所 | 短所 |
| --- | --- | --- | --- |
| A. Ebitengine の `DroppedFiles` | 既存の `handleDrops` を、`AbsPath` なしで `fs.FS` から開く形に直す。ドロップは js 版でも動く（`DroppedFiles` のドキュメントに「デスクトップとブラウザで動く」とある） | 追加の JS が要らない。デスクトップ版と同じ導線 | フォルダのドロップはブラウザ依存（`webkitGetAsEntry` を使う）。ファイルの選択ダイアログは出せない。モバイルではドロップ自体がない |
| B. `<input type="file" multiple>`（`webkitdirectory` も併用） | HTML 側にボタンを置き、`syscall/js` で `File` を読む（`arrayBuffer()`）。`FileReader` 相当で `[]byte` を Go 側に渡す | 全主要ブラウザで使える。モバイルでも動く | HTML と JS のブリッジが要る。ペースト・ドロップとは別の導線になる |
| C. File System Access API（`showDirectoryPicker`） | フォルダを直接開く | フォルダを扱いやすい | Chromium 系のみ（Firefox・Safari は未対応と認識している。**推測**。未検証） |

**推奨：A と B を併用する。**

- ドロップ（A）は既存の導線を最小の変更で流用でき、選択ダイアログ（B）は未対応の環境（モバイルなど）を補う。
- どちらも、読み込んだバイト列を `media` パッケージへ渡す入口を、**パスではなく `io.Reader` / `[]byte` / `fs.FS`** に変える。`media.DecodeAudio(path, ...)` と `media.LoadImages(dir)` をこの形に分けておけば、デスクトップ版もこの入口を使える。
- C は採用しない。対応が Chromium 系に限られるため。

## 3. 論点 2：書き出し

出力は動画（映像 + 音声）。ffmpeg の代わりになる手段を比較する。

事実の根拠：MDN の [`MediaRecorder.isTypeSupported()`](https://developer.mozilla.org/en-US/docs/Web/API/MediaRecorder/isTypeSupported_static)、[WebKit のブログ（MediaRecorder API）](https://webkit.org/blog/11353/mediarecorder-api/)、[Chromium の Intent to ship: MP4 container support for MediaRecorder](https://groups.google.com/a/chromium.org/g/blink-dev/c/p1OMVj1FrMI)、[ffmpeg.wasm のライセンスに関する議論（検索結果）](https://github.com/ffmpegwasm/ffmpeg.wasm/issues/263)、[FFmpeg の LICENSE](https://ffmpeg.org/doxygen/8.0/md_LICENSE.html)。

| 観点 | A. MediaRecorder | B. ffmpeg.wasm | C. WebCodecs（+ Go などで mux） |
| --- | --- | --- | --- |
| 仕組み | `canvas.captureStream()` と音声ストリームを録画する | ffmpeg を wasm にしたもの。フレームと音声を FS に書き、既存と同じ引数で変換する | `VideoEncoder` / `AudioEncoder` でフレームを直接エンコードし、MP4 / WebM に自前で詰める |
| 対応ブラウザ | 全主要ブラウザ（2021 年 4 月以降）。ただし**対応する形式が違う** | 全主要ブラウザ（wasm が動けばよい）。マルチスレッド版は `SharedArrayBuffer` が必要（下記） | Chromium 系は対応。Safari・Firefox は版による（**推測**。未検証。実装時に caniuse で再確認する） |
| 出力形式 | Chrome / Firefox は **webm**（VP8 / VP9 + Opus）。Safari は **mp4**（H.264 + AAC）で、WebM は Safari 18.4 で対応したとの情報がある。Chrome も mp4 の対応を進めている（OS のエンコーダがある場合）。**環境で変わるので `isTypeSupported` で選ぶ** | ffmpeg が対応するもの全て。**現行の mp4（H.264 + AAC）と同じ出力にできる** | 自由（コーデックが対応していれば）。コンテナは自前の mux が要る |
| 速度 | **リアルタイム**（動画の長さと同じ時間がかかる）。プレビューを再生しながら録る形になる | wasm のため遅い（ネイティブ ffmpeg より大幅に。数倍〜数十倍の差になりうる。**推測**。実測していない）。マルチスレッド版は速い | ハードウェアエンコードを使えるので**最も速い**。リアルタイムに縛られない |
| フレーム精度 | 録画中のフレーム落ちで、ビートとのずれが出うる（**推測**）。再生時刻に依存する | フレームを 1 枚ずつ渡すので正確（現行の書き出しと同じ方式） | フレームごとにタイムスタンプを付けられるので正確 |
| ライセンス | ブラウザ組み込み（追加の配布物なし） | ラッパー（`@ffmpeg/ffmpeg`）は MIT。コア（`@ffmpeg/core`）は FFmpeg のライセンスを継承する。FFmpeg は既定で LGPL v2.1+ だが、**libx264 は GPL**。x264 を含むビルドは GPL v2+ になる。**オーナーが GPL コアの使用と再配布を許可した**（下記「ライセンスの決定」）。配布時の条件も同節に整理した | ブラウザ組み込み。mux に外部ライブラリを使う場合はそのライセンスを確認する |
| 配布への影響 | なし | コアが約 30MB 級になる（**推測**。版による）。マルチスレッド版は `SharedArrayBuffer` 用に COOP / COEP ヘッダが必要で、GitHub Pages ではヘッダを設定できない。シングルスレッド版なら不要 | なし |
| 実装コスト | **小**。JS を数十行呼ぶだけ | 中。FS への書き込みとコアの読み込みが要る | **大**。mux の実装または選定が要る |

**推奨：段階的に進める。**

1. **第 1 段階：MediaRecorder（A）**で出す。最小の実装で動画を出せ、追加の配布物がなく、ライセンスの問題もない。出力形式は `MediaRecorder.isTypeSupported` で `video/mp4` を優先し、なければ `video/webm` にする。拡張子は実際の形式に合わせる。リアルタイムの制約と、webm になるブラウザがあることを、UI で明示する。
2. 品質（フレーム精度・速度）が不足したら、**第 2 段階で WebCodecs（C）**を検討する。ffmpeg.wasm（B）は、GPL のコア（libx264）の使用が許可された（下記「ライセンスの決定」）ので、mp4（H.264 + AAC）をデスクトップ版と同じ出力で出したい場合の選択肢になる。ライセンス上の障害はなくなったが、速度・コアのサイズ・配布条件とのトレードオフで選ぶ。LGPL のみのビルド（H.264 を含まない）では出力が webm になり、MediaRecorder と利点が変わらない（**推測**）。
3. ライセンスの判断（GPL コアの同梱可否）は**オーナーが決定した**。内容と配布時の条件は次の「ライセンスの決定」に書く。

録画の方式（A）は、Ebitengine の canvas を `document.querySelector("canvas")` で取り、`captureStream(30)` で映像を得る。音声は Web Audio の `MediaStreamDestination` に Ebitengine の出力を流す必要があるが、Ebitengine の `audio` は出力先を公開していないため、**別途 Web Audio で再生する経路を作る必要があるかもしれない**（**推測**。実装時に確認が必要）。この点は第 1 段階の最初の調査項目にする。

### ライセンスの決定（2026-12-02、オーナー）

**決定：ffmpeg.wasm の GPL コアを使う。再配布（Web 版としての公開を含む）も許可する。**

以下は配布物に生じる条件の整理である。**法的助言ではない。**配布する前に、使うコアの版に合わせて再確認すること。

事実（根拠）：

- `@ffmpeg/core` は `package.json` で `license: GPL-2.0-or-later` となっている。ビルド定義（`Dockerfile`）は `--enable-gpl --enable-libx264 --enable-libx265` などを指定している。一方、ラッパーの `@ffmpeg/ffmpeg` とリポジトリの `LICENSE` は MIT。（参照：`github.com/ffmpegwasm/ffmpeg.wasm` の `packages/core/package.json`、`Dockerfile`、`LICENSE`。2026-12-02 に確認）
- FFmpeg は、GPL の部品を有効にしたビルド（`--enable-gpl`）では、全体に GPL v2 以降が適用される。（参照：[FFmpeg Legal](https://ffmpeg.org/legal.html)）
- GPL v2 のバイナリを配布するときは、対応するソースを提供する義務がある（第 3 条）。ソースはバイナリと同じ場所から入手できるようにするか、書面での提供の申し出を付ける。ライセンス全文の添付、著作権・無保証の表示の維持も求められる（第 1・2 条）。（参照：[GPL v2 本文](https://www.gnu.org/licenses/old-licenses/gpl-2.0.html)）

配布物に生じる条件：

| 項目 | 内容 |
| --- | --- |
| ライセンス表記 | コアの GPL v2+ の全文と、FFmpeg・x264 などの著作権表示を、Web 版から辿れる場所（例：「ライセンス」ページ）に置く。コアには libvpx、libopus、libwebp など別ライセンスのライブラリも含まれるので、それぞれの表記要件も確認する |
| 対応するソースの提供 | 配布する `ffmpeg-core.wasm` / `ffmpeg-core.js` の**版に対応する**ソース（FFmpeg、x264 など、およびビルド定義）を、同じサイトに置くか、公式の該当タグへのリンクで示す。**推測**：公式タグへのリンクだけで足りるかは解釈が分かれうる。確実にするなら、同じ版のソースのアーカイブを自前でも置く |
| 自前配信か CDN か | コアを自分のサイト（GitHub Pages など）から配信すると、こちらが配布者になり、上の条件を満たす責任を負う。第三者の CDN から読み込めば責任の所在が変わるかもしれないが、**推測**であり、自前配信のほうが無難 |
| mad-maker 本体への影響 | コアは Go の wasm とは別の wasm / JS として読み込まれ、メッセージ（ワーカーへの `postMessage`）で通信する。GPL のコードを Go のバイナリに**リンクしない**ので、mad-maker の Go コードに GPL が及ぶ可能性は低いと考えられる（**推測**。GPL の「単なる集積（mere aggregation）」の考え方による。要専門家確認）。GPL コアを Go の wasm に静的に取り込む形にすると前提が崩れる |
| デスクトップ版 | ユーザー環境の `ffmpeg` を外部コマンドとして呼ぶ（`internal/export/export.go`）だけで、同梱も配布もしない。今回の決定の影響は受けない。デスクトップ版に ffmpeg を同梱する場合は別途判断する |
| CLAUDE.md との関係 | GPL v2+ と明記されたコードなので「ライセンス不明な外部コード」の禁止には当たらない。ただし**依存の追加**にあたるので、取り込む Issue / PR には `needs-human` を付ける |
| 本体のライセンス | 本体は All Rights Reserved のままでよい（上の**推測**が成り立つ場合）。GPL のコア部分だけは GPL の条件で公開される |

実装時の作業（別の Issue で行う）：

1. コアの版を固定し、ライセンス全文・著作権表示・対応ソースへのリンクを置く「ライセンス」ページを用意する。
2. コアを自前配信する。マルチスレッド版は COOP / COEP が必要で GitHub Pages では使えないので、シングルスレッド版を前提にする（論点 4）。
3. GPL コアと mad-maker 本体がメッセージ経由で分かれた構成を保つ（Go の wasm に取り込まない）。

## 4. 論点 3：デスクトップ版とのコードの共有

`internal/` のうち、パスや外部プロセスに触れない部分はそのまま共有できる。分けるのは「素材の入口」「書き出し」「起動」の 3 点。

| パッケージ / ファイル | 共有 | 方針 |
| --- | --- | --- |
| `internal/beat`、`internal/timeline`、`internal/effect` | 共有 | 変更なし |
| `internal/media`（デコード部分） | 共有 | 入口を `io.Reader` / `[]byte` に分け、パスを開く関数だけデスクトップ専用にする |
| `internal/media`（パスを開く部分：`LoadImages`、`OpenRoot`） | デスクトップ専用 | `//go:build !js` |
| `internal/app`（状態・レイアウト・描画） | 共有 | `State`、`ClassifyDrop` は名前だけで判定できる形を保つ |
| `internal/app/exportjob.go`、`exportflow.go` | 一部分ける | 書き出しの状態遷移は共有し、ffmpeg の起動と保存先の確認だけを差し替える（インターフェースにする） |
| `internal/export` | デスクトップ専用 | `//go:build !js`。Web 版は別パッケージ（例：`internal/webexport`、`//go:build js`）にする |
| `cmd/mad-maker/main.go` | 分ける | `main_desktop.go`（`!js`）と `main_web.go`（`js`）。フラグ解析はデスクトップのみ |

**推奨：** ビルドタグは `//go:build js && wasm`（Web）と `//go:build !js`（デスクトップ）の 2 系統にし、ファイル名の接尾辞（`_js.go`、`_desktop.go` など）で分ける。共有部分にはタグを付けない。差し替える部分は、小さなインターフェース（例：素材の読み込み、書き出しセッション）に切り出す。CLAUDE.md の「Ebitengine 依存は薄い層に閉じ込める」方針とも合う。

CI には `GOOS=js GOARCH=wasm go build ./...` と `go vet` を加える（`.github/` の変更なので `needs-human` が必要。この ADR の範囲外）。コンパイルだけでは論点 1 の取りこぼしを検出できないため、タグで分けて、Web 版でパスを使う関数をコンパイルエラーにするのが目的。

## 5. 論点 4：配布

| 選択肢 | 内容 | 長所 | 短所 |
| --- | --- | --- | --- |
| A. GitHub Pages | `main` から wasm と HTML を静的に配信する | 無料。設定が簡単。リポジトリと同じ場所 | 応答ヘッダを設定できない（COOP / COEP が使えない）。マルチスレッド ffmpeg.wasm は使えない。リポジトリが非公開の場合、Pages の可否はプランによる（**推測**。未確認） |
| B. Cloudflare Pages / Netlify など | ヘッダを設定できる静的ホスティング | COOP / COEP を設定できる | 別サービスのアカウントとシークレットが要る |
| C. 自前サーバー | 任意 | 自由 | 運用コストがかかる |

**推奨：A（GitHub Pages）。** 第 1 段階（MediaRecorder）は追加のヘッダが要らないため、GitHub Pages で足りる。ヘッダが必要になったら B に移る。

配布時の注意：

- `wasm_exec.js` は、使用する Go のバージョンのものを同梱する（`$(go env GOROOT)/lib/wasm/wasm_exec.js`。Go のライセンスは BSD 系で、`LICENSE` の確認が必要）。
- wasm は約 17MB（未圧縮）。配信時は gzip / brotli で圧縮する。GitHub Pages は gzip で配信する（**推測**）。
- GitHub Pages の公開用ワークフローは `.github/` 配下の変更になるため、**`needs-human`（人間の承認）が必要**。Issue を分けて、オーナーの承認を得る。
- 公開と再配布は、オーナーが許可した（「ライセンスの決定」）。本体は All Rights Reserved のまま。wasm からソースの一部が推測される可能性は残る（**推測**）。GPL コアを配信する場合は「ライセンスの決定」の条件に従う。

## 6. 決定（提案）と次の Issue 案

| 論点 | 提案 |
| --- | --- |
| 素材の読み込み | ドロップ（`DroppedFiles`）と `<input type="file">` の併用。`media` の入口を `io.Reader` / `[]byte` に分ける |
| 書き出し | 第 1 段階は MediaRecorder（mp4 を優先し、なければ webm）。第 2 段階で WebCodecs を検討。ffmpeg.wasm は GPL コアの使用がオーナーに許可されたので、mp4 をデスクトップ版と同じ形で出したい場合の選択肢にできる（配布条件は「ライセンスの決定」） |
| コード共有 | `js && wasm` と `!js` の 2 系統のビルドタグ。ロジックは共有し、入口・書き出し・起動だけ分ける |
| 配布 | GitHub Pages（ヘッダが要るなら他のホスティング） |

次の Issue 案（人間が優先度を決める）：

1. `media` の入口を `io.Reader` / `[]byte` に分けるリファクタ（デスクトップ版のテストで守れる）
2. 書き出しをインターフェースにして、ffmpeg 版を `!js` に閉じ込める
3. Web 版の `main_web.go`、`<input type="file">`、MediaRecorder による書き出し
4. GitHub Pages への公開ワークフロー（`needs-human`）
5. CI に `GOOS=js GOARCH=wasm go build ./...` を追加（`needs-human`）

## 未検証の事項

- ブラウザ上での実行（このリポジトリの wasm を実際に動かしての確認）は**していない**。上の「実行時の影響」は、ソースの読解と標準ライブラリ・Ebitengine のソースに基づく。
- 各ブラウザの対応状況は検索結果に基づく。実装時に caniuse と各ブラウザで再確認する。
- ffmpeg.wasm のコアのサイズと速度は実測していない。
- GPL コアの配布条件は、公式のライセンス文書とビルド定義の確認に基づく整理で、法的助言ではない。「推測」と書いた箇所（ソース提供の方法、本体への影響がないこと）は、配布前に専門家へ確認する。
