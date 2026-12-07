# 要求・要件・仕様

mad-maker の「何を作るか」をまとめたドキュメント。Issue（#2〜#12）に散らばっていた前提を、次の 3 層に整理する。

| 層 | ファイル | 書くこと | 主な読者 |
| --- | --- | --- | --- |
| 要求 | [01-needs.md](01-needs.md) | 誰の、どんな困りごとを、なぜ解決するか | オーナー |
| 要件 | [02-requirements.md](02-requirements.md) | アプリが満たすべき条件（機能・非機能）。ID で参照する | オーナー・Routine |
| 仕様 | [03-specification.md](03-specification.md) | 要件をどう実現するか（入出力、計算規則、操作、エラー） | Routine（実装・レビュー） |

## 運用ルール

- 正（Source of Truth）は Issue の完了条件。このドキュメントと Issue が食い違う場合は Issue を優先し、このドキュメントを直す PR を出す。
- 新しい Issue を書くときは、対応する要件 ID（`FR-xx` / `NFR-xx`）を本文に書く。
- Issue に書かれていない振る舞いは推測で実装しない。オーナーが決めたら、仕様の「決定事項」と本文に反映する。

## トレーサビリティ（要件 ↔ Issue）

| 要件 ID | 要件 | Issue |
| --- | --- | --- |
| FR-01 | 画像フォルダの読み込み | #4 |
| FR-02 | 音楽ファイルの読み込み | #6 |
| FR-03 | BPM の手動指定 | #8、#9 |
| FR-04 | BPM の自動検出 | #7 |
| FR-05 | 拍に合わせた画像の切り替え | #2、#12 |
| FR-06 | 拍に合わせたエフェクト | #3 |
| FR-07 | プレビュー再生 | #8 |
| FR-08 | 画面操作での素材読み込み・設定 | #9 |
| FR-09 | mp4 書き出し | #10 |
| FR-10 | Web 版（WASM） | #11（方針決めのみ） |
| NFR-01〜NFR-08 | 非機能要件 | 全 Issue 共通 |

### UI の MyGo への移行（ADR 0002）


要件の ID は変わらない。UI の実装先と画面デザインが変わったため、次の Issue で移行した（すべて完了）。

| 内容 | Issue | 状態 |
| --- | --- | --- |
| ADR 0002（方針）、本ドキュメントと CLAUDE.md・README の更新 | #33、#34 | 完了（ADR 0002 は採用） |
| `internal/editor` への切り出し、`internal/render`（純 Go 描画） | #35、#36 | 完了 |
| MyGo の導入・テーマ、音声デコード・再生の切り替え | #37、#38 | 完了 |
| 画面：素材待ち、読み込み中・エラー、編集画面、プレビュー、タイムライン、書き出しダイアログ | #39、#40、#41、#42、#43、#44 | 完了 |
| Ebitengine 版の削除、CI、配布物、ドキュメントの仕上げ | #45、#46、#47、#48 | 完了 |

要件ごとの、いまの実装先（MyGo 版）は次のとおり。

| 要件 ID | 実装 |
| --- | --- |
| FR-01、FR-02 | `internal/media`、素材待ち画面（`internal/ui/waiting.go`） |
| FR-03、FR-04 | `internal/beat`、`internal/editor`（状態機械）、設定パネル（`internal/ui/editor.go`、`controls.go`） |
| FR-05、FR-06 | `internal/timeline`、`internal/effect`、タイムライン（`internal/ui/timeline.go`） |
| FR-07 | プレビューと再生（`internal/ui/preview.go`、`playback.go`） |
| FR-08 | `internal/ui`（素材待ち・読み込み中・エラー・編集画面） |
| FR-09 | `internal/export`、`internal/render`、書き出しダイアログ（`internal/ui/export.go`） |
| NFR-01〜NFR-08 | 全体。確認の状況は [ADR 0002 の「実装後の結果」](../adr/0002-ui-mygo.md) |
