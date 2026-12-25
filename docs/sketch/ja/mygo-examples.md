# mygo の examples と agent-history を作って分かったこと

[mygo.md](./mygo.md) の調査をもとに `examples/` に Native UI のサンプルを、`apps/agent-history` に少し大きいアプリを作り、テスト・起動・パッケージ化まで試した記録。

- 環境: Ubuntu 24.04 (amd64), Go 1.27.5, mygo v1.0.0-beta.16、Xvfb の仮想画面、GPU なし、Bun なし
- 日付: 2026-12-25
- macOS と Windows はビルドが通ることだけを確かめた。実行はしていない

## examples

| ディレクトリ | 内容 | 試した API |
|---|---|---|
| `examples/counter` | 最小のカウンター | `NewSignal`, `Column/Row`, `Textf`, `Button/PrimaryButton`, `OnClick`, `Key` |
| `examples/todo` | Todo リスト | `TextInput` + `OnSubmit`（Enter）, `Checkbox`, `ScrollView`, `For`, `Disabled`, `Label` |
| `examples/async` | goroutine の結果を反映 | `c.Post`, `Show`, `Spinner`, `c.Now()` + `c.After()`（時計） |
| `examples/customwidget` | mygo に無い部品を自作する | `Draw`, `OnPointer`, `OnKey`, `ToggleBase`（[mygo-custom-widgets.md](./mygo-custom-widgets.md)） |

それぞれに `main_test.go`（`ui.NewTester` でウィンドウ無しに操作するテスト）がある。

```sh
go test ./...                          # 全テスト（ウィンドウは開かない）
SNAPSHOT=/tmp/todo.png go test ./examples/todo   # 描画結果を PNG で保存
go test -tags e2e ./examples/counter   # 実ウィンドウでの E2E（mygo-testing.md）
go run ./examples/counter              # 普通に起動
go tool mygo dev examples/counter      # live reload で開発
go tool mygo dev -web examples/counter # ブラウザで開発
go tool mygo build examples/counter    # 配布物を作る
```

### 結果

| 項目 | 結果 |
|---|---|
| `go test ./...`、`-race`、`go vet`、`go tool mygo vet` | OK。GTK もディスプレイも無い状態でも通る |
| 実ウィンドウ（`xvfb-run`） | OK。4 つとも起動して操作できた。D-Bus が無いという警告は出るが支障はない |
| `go tool mygo dev` | OK。ビルド → 起動 → 変更待ちになる |
| `go tool mygo dev -web` | OK。wasm（15.6 MB）をビルドして配信し、HTTP 200 が返る。ブラウザでの表示は見ていない |
| `go tool mygo build` | OK（下の表） |

`go tool mygo build` で counter を作ったときのサイズ。どれも Linux 上で作った。

| 対象 | できるもの |
|---|---|
| linux/amd64 | 実行ファイル 8.4 MB、`.deb` / `.rpm` / `.tar.gz` が各 3.6 MB、`PKGBUILD`、`.desktop`、`install.sh` |
| darwin/arm64 | `.app` 8.1 MB（`.dmg` は macOS でしか作れず、飛ばされる） |
| windows/amd64 | `.exe` 9.6 MB（`-skip-installer` を付けた） |
| web | wasm 12.3 MB と `index.html`、`wasm_exec.js` |

素の `go build` では counter が 15.6 MB、agent-history が 25.9 MB（linux/amd64）。`mygo build` はインスペクターなどの開発用の機能を抜くので小さくなる。

## 必要なことと、はまりどころ

### 環境・セットアップ

1. **Go 1.27.3 以上**。mygo の go.mod が要求するので、利用側の go.mod もそれ以上になる。
2. **Native UI なら Go だけで足りる**。Linux で実際に窓を出すには GTK 4.14 以上（`libgtk-4-1`）も要る。テストには要らない。Bun は Web フロントを使うときだけ。
3. CLI は `go get -tool github.com/egoist/mygo/cmd/mygo@<ver>` で go.mod の `tool` にして `go tool mygo` で使うと、ライブラリと揃う。バージョンを上げるときは `go get` の後に `go mod tidy` もする（しないと `missing go.sum entry` で `go tool mygo` が動かない）。
4. `mygo init -template native <dir>` が作るのは `main.go` / `main_test.go` / `mygo.json` / `resources/icon.png` と、エージェント向けの skill（`.agents/skills/mygo-skills/` と `.claude/skills/mygo-skills/`）。skill の中身は案内だけで、本文は `go tool mygo skills` で読む。

### リポジトリ構成

5. **1 つの go.mod に複数のアプリを置ける**。`mygo dev [dir]` / `mygo build [dir]` はディレクトリを引数に取る。
6. **`mygo.json` は無くても動く**。名前はディレクトリ名、version は `0.1.0`、出力先は `<dir>/dist/` になる。配布するなら `identifier` などを書く（init の雛形は `"out": "build"`）。
7. `.gitignore` に入れるもの: `.mygo/`（dev 用のアプリ）、`dist/`（または `build/`）。
8. Native UI だけのアプリは、`mygo.json` に `"linux": {"webview": false}` を書くと `.deb` などの依存から WebKitGTK が外れる（ドキュメントより）。

### コードの書き方

9. **`ui.For` の key は重複させない**。同じ key が 2 つあると、後の行は黙って表示されない（`["a","a","b"]` で `a` と `b` だけが出た）。同じ親の下で `Element.Key` が重複したときはログに出るだけで、Tester も落ちない。
10. 同じ文字のボタンが並ぶとき（"Delete" など）は `.Label("Delete "+title)` を付ける。テストで `tt.Click("Delete xxx")` と指せて、スクリーンリーダーにも伝わる。
11. **読み込みの途中かどうかは、最初の値で表す**。view の本体で `loading.Set(true)` と書くのは誤りで、`tt.OwnedWrites()` に出る。`ui.NewSignal(true)` で始める。
12. 別 goroutine からは `c.Post`。`c` は view の中で `ui.Current()` から取っておく。

### 実行・確認

13. **ターミナルから `screencapture` するとウィンドウが写らない**（macOS。画面収録の権限が無いと壁紙だけになる）。見た目は `tt.Image()` か automation の `capture` で確かめる。
14. 署名や公証に要るものは `go tool mygo doctor` で分かる。`--json` もある。

## 応用: `apps/agent-history`

Claude Code / Codex / Devin / OpenCode の過去のセッションを一覧して読む GUI（`go run ./apps/agent-history`）。セッションファイルの形式は [claude-code-session-files.md](./claude-code-session-files.md) などを参照。

使ったもの:

- `ui.Split` … サイドバーと本文の 2 ペイン。幅は `*ui.Signal[float32]`。`Collapsed(signal)` で畳むこともできる（このアプリでは使っていない）
- `ui.List(rows, key, row)` … 仮想化リスト。`Select(signal)` で選択、`Header(fn)` でプロジェクト名の見出しを上に固定（見出しは選択されない）、`RowLabel` で読み上げと頭文字での選択
- `ui.SearchField` と `ui.NewMemoFunc(a.filter, slices.Equal)` … 絞り込み。検索語・エージェント・一覧のどれが変わっても計算し直される
- `ui/markdown` の `markdown.View(text, &opts)` … 返答を Markdown で表示
- `ui.Collapsible(label, open, fn)` … ツール呼び出し・thinking・要約の折りたたみ。開閉は項目ごとの `*ui.Signal[bool]`
- `ui.MenuButton` … コピーの粒度を選ぶメニュー。`c.WriteClipboard` でコピー

気づいたこと:

- **状態は「signal」と「signal から計算する memo」に分ける**と、更新の呼び忘れが起きない。選択が変わったときの読み込みのような副作用だけ `ui.Watch` に書く。
- **モデルに置く memo は view の外（`newApp`）で作る**。view の中で作った memo は、その view と一緒に終わる。
- **リストの選択は key で持つ**ので、絞り込みで一度消えた行も、絞り込みを戻せば選択されたまま現れる。
- **読み直す間、一覧は作り直さずに `Hidden` で隠す**。中身が残るので、マスクを切り替えて会話を読み直しても、読んでいた位置に戻る。隠している間はマスク前の内容も見えない（どちらもテストで確かめた）。
- **選択中の行の文字色は上書きしない**。リストが背景に合わせて決める。フォーカスが無いと選択の背景は灰色になるので、`AccentText` を決め打ちすると読みにくい。
- **狭い所の選択肢は `ui.Segmented` でなく `ui.Select`**。Segmented は幅が足りないと後ろの選択肢が切れて見えなくなる（幅 240 に 5 つ並べて確かめた）。`FillEqually()` を付けると等幅になり、入らない文字は省略記号になる。
- goroutine での読み込みは、同期の実装に差し替えずにテストできる。コピーした内容は `tt.Clipboard()` で読める。

## まだ試していないもの

- Web page 版（Bun、`mygo.Bind` と生成される TS クライアント）
- Table / Router など。Code editor は [mygo-code-editor.md](./mygo-code-editor.md)
- メニュー・トレイ・通知などのデスクトップ API
- macOS / Windows での実行、GPU での描画、日本語入力、スクリーンリーダー
