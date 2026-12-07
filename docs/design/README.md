# 画面デザイン

mad-maker のデスクトップアプリの画面デザイン。UI は MyGo で実装する（[ADR 0002](../adr/0002-ui-mygo.md)）。画面の構成と状態の対応は [仕様 8.6](../requirements/03-specification.md#86-画面) に書く。

- デザイン（正）：<https://claude.ai/artifact/RbXjbRkw9apw5o1aR7Kky8>（TaviNikkiy デザインシステム、ダーク）
- デザインと仕様が食い違うときは、[仕様](../requirements/03-specification.md)を優先し、このドキュメントか仕様を直す PR を出す。

## 4 画面

デザインのアートボード名は、上のデザイン内のファイル名。アートボードへのリンクは `<デザインの URL>#artboard-<名前>`（`.dc.html` を除き、記号は `-`）。

| 画面 | 対応する状態 | アートボード |
| --- | --- | --- |
| 編集画面 | プレビュー可能 | [Main](https://claude.ai/artifact/RbXjbRkw9apw5o1aR7Kky8#artboard-Main) |
| 素材待ち（ドラッグ＆ドロップ） | 素材待ち | [Drop](https://claude.ai/artifact/RbXjbRkw9apw5o1aR7Kky8#artboard-Drop) |
| 読み込み中・エラー | 読み込み中、エラー | [Loading](https://claude.ai/artifact/RbXjbRkw9apw5o1aR7Kky8#artboard-Loading) |
| 書き出し中・上書き確認 | 書き出し中、上書き確認 | [Export](https://claude.ai/artifact/RbXjbRkw9apw5o1aR7Kky8#artboard-Export) |

リンクの形式はデザインの編集ツールの説明に基づく。実際に開けるかは未確認。

## デザイントークン（TaviNikkiy デザインシステム、ダーク）

ダークテーマのみ（[D-12](../requirements/03-specification.md#決定事項)）。

### 色

| 用途 | 値 |
| --- | --- |
| 背景 | `#141414` |
| パネル | `#1e1e1e` |
| カード | `#2b2b2b` |
| 区切り線 | `#303030` |
| 強い区切り | `#383838` |
| 本文 | `#f0f0f0` |
| 補助テキスト | `#bdbdbd`（`#a0a0a0` 未満の暗さは文字に使わない） |
| アクセント（ライム） | `#c4e840`（その上の文字 `#3a4800`） |
| エラー | `#ff6b6b`（背景 `#3a1f1f`） |
| 成功 | `#66bb6a` |

### エフェクトの色

| 種類 | 値 |
| --- | --- |
| フラッシュ | `#f0f0f0` |
| ズーム | `#4ecfd4` |
| シェイク | `#ff9f43` |

### 画像クリップの色

順に循環する。上に載せる文字は `#1a1a1a`。

`#ff6bad` → `#4ecfd4` → `#c3b0e0` → `#5ab6f6` → `#ff9f43` → `#c4e840`

### 角丸・文字

- 角丸：パネル 20px、カード 16〜32px、ボタンは完全な丸（ピル）、アイコンの台座は 32%
- 文字：システムフォント（`ui-sans-serif, system-ui`）、数値はモノスペース。太さは 400 / 700 のみ
