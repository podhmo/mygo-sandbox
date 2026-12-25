# mygo 1.0 beta の調査メモ

ブラウザ UI のファイルビューア [folio](https://github.com/podhmo/folio) の本文表示を mygo の native UI で書き直してみて、分かったことの記録。[mygo.md](./mygo.md) に 1.0 の書き方をまとめてある。後半は、このリポジトリの examples と agent-history を v0.7.4 から移したときの記録。

- 環境: Ubuntu 24.04 (amd64), Go 1.27.5, mygo v1.0.0-beta.16、Xvfb の仮想画面、GPU なし
- 日付: 2026-12-25
- 一次資料: モジュール同梱の `docs/ui/migration.md`（0.x からの変更）, `views.md`, `data.md`, `code-editor.md`, `testing.md`
- コード: folio の [`claude/project-thread-ei0ofk` ブランチ](https://github.com/podhmo/folio/tree/claude/project-thread-ei0ofk)の `gui*.go`
- macOS と Windows はビルドが通ることだけを確認した。実行はしていない

## 0.x との違い

| | v0.7.4 | 1.0 beta |
|---|---|---|
| view | `func(c *ui.Context)` が毎フレーム動く | `func()` が **一度だけ** 動き、signal に結びつけた所だけが更新される |
| 状態 | 普通の変数 | `ui.NewSignal`。`Get` は追跡し、`Peek` は追跡しない |
| イベント | `if ui.Button(c, "x").Clicked()` | `ui.Button("x").OnClick(func() {...})` |
| 見た目 | `.Padding(8).Gap(4)` | `.Style(s.Padding(8), s.Gap(4))`（`style` パッケージ） |
| 別 goroutine から | `win.Update` | view の中で `c := ui.Current()` を取っておき `c.Post` |
| Linux の依存 | GTK 3 | **GTK 4.14 以上**（Ubuntu 24.04 は `libgtk-4-1`）。無いと起動時に終了する |

- バージョンは v0.7.4（11/1）→ v0.11.1（12/2）→ v1.0.0-beta.1（12/7）→ beta.16（12/25）。`@latest` は正式版を優先するので v0.11.1 になる。1.0 を試すにはバージョンを明示する。
- `mygo migrate-ui` が機械的な書き換えをする。このリポジトリで試した結果は「0.x のコードを移す」に書いた。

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

- `ui.NewTester(view, w, h)` は 1.0 でも使える。`c.Post` は `tt.Frame()` で流れるので、**goroutine で読み込む処理を差し替えずにテストできた**（終わるまで `tt.Frame()` を繰り返す）。v0.7.4 では差し替えが必要だった
- `tt.Untracked()`（追跡されない `Get`）と `tt.OwnedWrites()`（書いてはいけない所での `Set`）を最後に確かめると、signal の使い間違いが見つかる
- `tt.Type` は入力欄に文字を入れる。ショートカットは `tt.Key(ui.Shift, ui.KeyJ)` で送る
- 実際の窓は `plugins/automation` で操作する。`idle` メソッドで描画が落ち着くまで待てる。`input` は OS の入力経路を通り、ドラッグ選択と Ctrl+C、Ctrl+V まで確かめられた
- CI やコンテナでは `xvfb-run` で動く。D-Bus が無いという警告は出るが支障はなかった
- `go run github.com/egoist/mygo/cmd/mygo@v1.0.0-beta.16 vet .` は go.mod に tool を足さなくても動く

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

## 0.x のコードを移す（examples と agent-history）

v0.7.4 で書いた 4 つの examples と agent-history を beta.16 に移した。機能は減らしていない。

### 進め方

1. go.mod を上げる **前に** `go run github.com/egoist/mygo/cmd/mygo@v1.0.0-beta.16 migrate-ui .` で対象を見る。`-write` を付けると書き換える。先にライブラリだけ `go get` で上げると、`go tool mygo` は `missing go.sum entry` で動かない（`go mod tidy` で直る）。
2. `migrate-ui` は 8 ファイルを書き換え、69 個の TODO を残した。そのままではビルドは通らなかった。スタイルの対応（`.Padding(16).Gap(8)` → `.Style(s.Padding(16), s.Gap(8))`）を知るには便利だが、状態の持ち方は人が決めるしかない。今回は出力を参考にして書き直した。
3. `import` の直後が関数のコメントだったファイル（`chip.go`）では、コメントが `import` の括弧の中に移った。`-write` の後は差分を見る。
4. `go tool mygo vet <dir>` と、テストの `Untracked` / `OwnedWrites` で仕上げる。`OwnedWrites` は、view の本体で `loading.Set(true)` していたのを実際に見つけた（最初の値として渡すように直した）。

### agent-history で変わったこと

| v0.7.4 | 1.0 ベータ |
|---|---|
| `app` のフィールドと `filter()` の呼び出し | signal と、そこから計算する `ui.NewMemoFunc(a.filter, slices.Equal)`。呼び忘れが起きない |
| `ui.ListState` と行番号での選択 | `ui.List(rows, key, row).Select(selected)`。選択は key なので、絞り込みを戻すと選択も戻る |
| 毎フレーム `selected` を見て読み込む | `ui.Watch(selected.Get, ...)` |
| `loadEntries` を関数フィールドにしてテストで差し替え | 差し替え無し。goroutine のままテストする |
| 開閉状態の `[]bool` | 項目ごとの `*ui.Signal[bool]` |
| `c.Services().WriteClipboard` | `c.WriteClipboard` |

- **読み直す間、一覧は作り直さずに `Hidden` で隠す**。`Hidden` は中身を残すので、マスクを切り替えて会話を読み直しても、読んでいた位置に戻る。隠している間はマスク前の内容も見えない（どちらもテストで確かめた）。
- 選択中の行の文字色は、上書きしなければリストが背景に合わせて決める。一覧にフォーカスが無いと選択の背景は灰色になるので、`AccentText` を決め打ちすると読みにくくなる。
- モデルに置く memo は view の外（`newApp`）で作る。view の中で作った memo は、その view と一緒に終わる。
- 見た目は v0.7.4 とほぼ同じになった。違いは文字や間隔の数ピクセル程度。

### 数字

| | v0.7.4 | 1.0.0-beta.16 |
|---|---:|---:|
| counter のバイナリ（`go build`、linux/amd64） | 14.1 MB | 15.6 MB |
| agent-history のバイナリ（同上） | 21.6 MB | 25.9 MB |

### 確認したこと

- Linux（Xvfb）: `go test ./...`、`-race`、`mygo vet`。実ウィンドウは counter と customwidget の E2E を 4 回ずつ。agent-history（testdata で起動）、todo、async も automation で一通り操作した
- macOS と Windows: `CGO_ENABLED=0` でのビルドだけ

## 未確認

- macOS での表示と操作、GPU での描画
- 日本語入力（変換中の表示、`NoInputMethod` を付けたときのショートカット）
- スクリーンリーダー
