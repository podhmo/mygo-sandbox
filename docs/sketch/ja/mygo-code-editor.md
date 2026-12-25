# mygo のコードエディタで長い本文を表示する

ブラウザ UI のファイルビューア [folio](https://github.com/podhmo/folio) の本文表示を mygo の native UI（`ui/editor`）で書いてみて、分かったことの記録。mygo の書き方は [mygo.md](./mygo.md)、テストの仕方は [mygo-testing.md](./mygo-testing.md)。

- 環境: Ubuntu 24.04 (amd64), Go 1.27.5, mygo v1.0.0-beta.16、Xvfb の仮想画面、GPU なし
- 日付: 2026-12-25
- 一次資料: モジュール同梱の `docs/ui/code-editor.md`, `text.md`, `list.md`
- コード: folio の [`claude/project-thread-ei0ofk` ブランチ](https://github.com/podhmo/folio/tree/claude/project-thread-ei0ofk)の `gui*.go`
- macOS と Windows はビルドが通ることだけを確認した。実行はしていない

## 長い本文は List ではなくコードエディタに載せる

最初に `ui.List` と `Selectable` を検討した。List は見えている行しか作らず、`docs/ui/text.md` には選択中のテキストが取り除かれると選択が消えるとある。画面外まで続く選択には向かない（文書からの判断で、実際には試していない）。

`ui/editor` を `ReadOnly` で使うと、必要なものがほとんど揃っていた。

- 複数ファイルの行を 1 つの `Buffer` にまとめて入れ、ファイル名の見出しと「n 行省略」は `SetBlocks` で行の間に挟む。ブロックは本文ではないので、選択やコピーに混ざらない
- 行 → 元のファイルと行番号の対応は自分で持つ。行番号は `LineNumbersOff` にして、左に並べた `Box` の `Draw` で描く（`Rect(offset)` で位置を取る）
- grep の強調は `TextBackgrounds`。ページ内検索は内蔵の検索バーがそのまま使えた
- ファイルごとに言語を変えるには、`Language.Tokenizer` に `editor.HighlighterFunc` を渡し、`Tokens(i, …)` で行番号から言語を選ぶ
- 折り返し、日本語、結合絵文字、1 行 1 MB のファイルは崩れずに表示できた

## はまりどころ

1. **`ReadOnly` のエディタには文字入力が届かない**。`OnInput` に来るのは `InputKeyDown` だけで、`InputText` は来ない。`+` や `?` のような記号のショートカットは、配列ごとのキー（US は Shift+=、JIS は Shift+;）を自分で並べる。
2. **ブロックの高さは次のレイアウトまで反映されない**。`SetBlocks` の直後に `LineTop` を読むと古い高さで計算される。位置を戻す処理はレイアウト後（ここでは `Draw` から `c.Post`）にもう一度行った。
3. **`LineTop` は行の上のブロックも含んだ上端**を返す。文字の上端が要るときはブロックの高さを足す。
4. **エディタの右クリックメニューの Copy は `OnInput` を通らない**。Ctrl+C と編集メニューの copy は `OnInput` で差し替えられるが、右クリックの Copy は素の選択文字列になる。`editor.View(st).ContextMenu(...)` でメニューごと置き換えた。
5. `State` のフィールドは、変えたあと `st.Refresh()` を呼ぶまで効かない。
6. `Buffer` は単独の CR でも改行する。行の対応がずれるので、入れる前に空白に置き換え、コピーは元の行から作った。
7. `NumberInput` は増減ボタンを含めた幅になる。`Width(64)` では数字が見えず、112 で収まった。
8. `ui.Dialog` の中身は `func(panel ui.Element)`、`OnKey` は処理したかどうかを `bool` で返す。

## テスト

- 選択とコピーは automation の `input` で確かめられた（ドラッグで選択し、Ctrl+C、Ctrl+V）。OS の入力と同じ経路を通る
- `tt.Type` は入力欄に文字を入れるもの。ショートカットは `tt.Key(ui.Shift, ui.KeyJ)` で送る

## 計測

合成データを読んだときの値。起動は 5 回、ほかは 15 回の中央値。入力から反映までには、連打をまとめるための 160 ms の待ちを含む。

| | 200 ファイル（計 10 万行。1 ページに出るのは先頭の 3 万行まで） | 3 万行（1 ファイル） |
|---|---:|---:|
| 起動から表示まで | 127 ms | 121 ms |
| grep を入力 | 215 ms | 198 ms |
| grep を消して全文に戻す | 204 ms | 201 ms |
| メモリ（PSS） | 83 MiB | 78 MiB |

3 万行をホイールで送ったときの組み立てと描画命令の生成は、`MYGO_FRAME_STATS=all` で中央値 0.4 ms、最大 1.6 ms。画面への転送は含まない。

バイナリは約 25 MB（strip なし。mygo を使わない同じツールは 12 MB）。

## 未確認

- macOS での表示と操作、GPU での描画
- 日本語入力（変換中の表示、`NoInputMethod` を付けたときのショートカット）
- スクリーンリーダー
