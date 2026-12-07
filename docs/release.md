# 配布物の作り方（macOS / Windows / Linux）

mad-maker は MyGo のパッケージング機能（`mygo build`）で、配布物（アプリバンドルとディスクイメージ、Windows のインストーラー、Debian / RPM パッケージなど）を作る。この文書は、**手元で作る手順**と、**まだ有効にしていないこと（署名・公証・自動更新）**、配布物の作成を自動化する案をまとめる。

事実には根拠（実行したコマンドや MyGo のドキュメント）を付ける。根拠のない推測は「**推測**」と明記する。

## 設定

| ファイル | 内容 |
| --- | --- |
| `mygo.json` | アプリ名「mad-maker」、識別子 `io.github.o-ga09.mad-maker`、バージョン `0.1.0`、著作権、アイコン、起動するパッケージ（`./cmd/mad-maker`）、Linux の設定（Web ビューは使わない＝GTK のみに依存） |
| `resources/icon.png` | アプリのアイコン（1024×1024 の PNG）。**自作**：`resources/icon.go`（`go run resources/icon.go`）がコードだけで描く。外部の素材は使っていない（ライセンスの問題がない）。MyGo が macOS の `.icns`、Windows の実行ファイルのアイコン、Linux のデスクトップエントリのアイコンに変換する |

- 識別子は、システムが設定や権限の登録に使うので、**リリース後は変えない**（MyGo のドキュメント `docs/distribution.md`）。
- バージョンは `mygo.json` の `version` で決める。`App.Version()` が返し、将来の自動更新が比べる値になる。リリースのたびに上げる。
- ライセンスは `LicenseRef-All-Rights-Reserved`（本体は All Rights Reserved。CLAUDE.md）。

## 手元で作る

準備：Go（`go.mod` の `go` 行以上）。MyGo のコマンドは、リポジトリの `go.mod` に追加せず、バージョンを指定して `go run` で呼ぶ（依存を増やさないため）。

```sh
# 自分のマシンのプラットフォーム向け
go run github.com/egoist/mygo/cmd/mygo@v1.0.0-beta.2 build

# プラットフォームを指定する（MyGo は cgo を使わないので、どのマシンからでも全プラットフォームをコンパイルできる）
go run github.com/egoist/mygo/cmd/mygo@v1.0.0-beta.2 build \
  -platform darwin/universal,windows/amd64,windows/arm64,linux/amd64,linux/arm64
```

出力は `build/<os>-<arch>/`（`.gitignore` で除外済み。コミットしない）。`-o` で出力先を変えられる。MyGo のバージョンは ADR 0002 のとおり固定し、更新は別 Issue で行う。

### 実際に試した結果（Linux x86-64 のマシン、MyGo v1.0.0-beta.2）

| ターゲット | 結果 |
| --- | --- |
| `linux/amd64` | **作れた**：`mad-maker`（約 10MB）、`mad-maker.desktop`、アイコン、`mad-maker_0.1.0_amd64.deb`（約 4.3MB。`Depends: libgtk-4-1 (>= 4.14)`）、`mad-maker-0.1.0-1.x86_64.rpm`、`mad-maker-0.1.0-linux-amd64.tar.gz`（`install.sh` つき）、`PKGBUILD` |
| `windows/amd64` | **実行ファイル `mad-maker.exe`（約 10.9MB）まで作れた**。インストーラーは、NSIS（`makensis`）が無いのでスキップされた |
| `darwin/universal` | **`mad-maker.app`（約 20.6MB）まで作れた**（署名はアドホック）。ディスクイメージ（`.dmg`）は macOS でないと作れずスキップされた |

### macOS

- macOS 上で `-platform darwin/universal`（または `darwin/arm64`、`darwin/amd64`）。`.app` と `.dmg`（`mad-maker-0.1.0.dmg`）ができる。
- `.app` は署名しないと（アドホック署名のままだと）、**作ったマシン以外では Gatekeeper に止められる**。他のユーザーに配るには署名と公証が要る（下記の「オーナーの判断事項」）。

### Windows

- 実行ファイルは Linux や macOS からも作れる。**インストーラー（`mad-maker-setup-0.1.0-amd64.exe`）には [NSIS](https://nsis.sourceforge.io/)（`makensis`）が要る**。インストールして PATH を通してから `mygo build -platform windows/amd64`。インストーラーはユーザーごとのインストール（`%LOCALAPPDATA%\Programs`）で、管理者権限は要らない。
- 署名しないと、SmartScreen が警告を出す（MyGo のドキュメント）。

### Linux

- `.deb`・`.rpm`・`PKGBUILD`・`.tar.gz`（`install.sh`）が一度にできる（`linux.formats` で絞れる）。インストール先は `/opt/mad-maker`。
- 依存は **GTK 4.14 以上**だけ（Web ビューは使わないので WebKitGTK は要らない）。**実機で動くかは未確認**（この環境には GTK 4 も GPU もなく、起動していない。ADR 0002「未検証の事項」）。

## ffmpeg は同梱しない

mp4 の書き出しは、外部コマンドの `ffmpeg` を呼ぶ（`internal/export`）。**配布物には ffmpeg を同梱しない**ので、ユーザーが別途インストールして PATH を通す必要がある。見つからないときは、アプリが書き出しのダイアログでインストール方法を案内する（macOS：`brew install ffmpeg`、Ubuntu / Debian：`sudo apt install ffmpeg`、Windows：`winget install ffmpeg`）。同梱しない理由：ffmpeg のライセンス（GPL になるビルドがある。ADR 0001「ライセンスの決定」）と、配布物の大きさ。

`.deb` / `.rpm` は ffmpeg に依存を宣言していない。**推測**：`linux.depends` に `ffmpeg` を足せば、パッケージが自動で入れるようにできる（MyGo のドキュメントにある `depends`）。必要ならオーナーの判断で別 Issue にする。

## この Issue では有効にしないこと（オーナーの判断事項）

次は**実装も有効化もしていない**。必要になったら、オーナーが判断して別の Issue にする。

- **Linux パッケージの maintainer**：`mygo.json` の `linux.maintainer` は名前（`o-ga09`）のみ。MyGo のドキュメントの書式は `Name <email>` なので、配布する前に、連絡先のメールアドレスを入れるか（パッケージに載って公開される）、名前のままにするかを、オーナーが決める。

### コード署名・公証

| 対象 | 必要なもの | 費用・備考 |
| --- | --- | --- |
| macOS の署名と公証 | Apple Developer Program への加入、`Developer ID Application` 証明書、公証用の資格情報（`xcrun notarytool store-credentials`。CI なら App Store Connect の API キー）。`mygo.json` の `macos.signingIdentity` と `macos.notarize` | 年額 99 米ドル（Apple の公開価格。**推測**：改定されうる）。署名と公証は macOS で行う（Linux からは rcodesign などのコマンドを `macos.signCommand` に設定すれば可能。MyGo のドキュメント） |
| Windows の署名 | コード署名証明書（`.pfx`、または EV 証明書とそのトークン）、`windows.certificate` または `windows.signCommand` | 証明書は発行元によって年額数万円〜（**推測**）。署名しなくても配れるが、SmartScreen の警告が出る |
| Linux | 署名は必須ではない | パッケージの署名（GPG）をしたい場合は別途 |

秘密情報（証明書・パスワード・API キー）は、**GitHub Secrets に置き、Actions の中だけで使う**（CLAUDE.md の「秘密情報」）。リポジトリにも Routine の環境にも置かない。

### 自動更新

MyGo の自動更新（署名つきの更新アーカイブ、差分更新）は、`mygo.json` の `updates`（公開鍵、更新の配布元）を設定すると有効になる（MyGo のドキュメント `docs/updates.md`）。**設定していないので無効**。必要なもの：更新の署名鍵（秘密鍵は GitHub Secrets）、更新の配布元（GitHub Releases など）、コード署名（macOS では署名済みのアプリでないと、更新が開けなくなる）。

## 配布物の作成を GitHub Actions で自動化する案（ワークフローは追加していない）

**案（推奨）**：タグ（`v*`）の push で動くワークフローを追加し、次のように作る。

1. `ubuntu-latest` 1 台で、`mygo build -platform linux/amd64,linux/arm64,windows/amd64,windows/arm64` を実行（Windows のインストーラーには `makensis` を apt で入れる）。
2. `macos-latest` で `-platform darwin/universal` を実行して `.dmg` を作る（署名・公証を有効にする場合は、ここで Secrets を使う）。
3. 作った配布物とチェックサムを、GitHub Release に添付する。

注意：

- `.github/` の変更なので、追加するときは `needs-human`（CLAUDE.md）。
- 署名なしのまま公開すると、macOS と Windows で警告が出る。**公開する前に、上の署名の判断が要る**。
- ライセンスは All Rights Reserved。配布物の公開（誰がダウンロードできるか）はリポジトリの公開設定と合わせてオーナーが決める。ffmpeg の GPL コアに関する条件は ADR 0001 のとおり、Web 版の話で、デスクトップ版は ffmpeg を同梱しないので該当しない。
- 手元の手順（上）を、実機（各 OS）で一度通してから自動化する。

## 未確認

- 各 OS の実機での、インストールと起動（この環境は Linux で、GTK 4・GPU・音声デバイスがない）
- Windows のインストーラー（NSIS が無く作れていない）と macOS の `.dmg`（macOS でないと作れない）
- 署名・公証・自動更新（有効にしていない）
