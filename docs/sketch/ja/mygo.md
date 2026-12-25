# mygo (MyGo!!!!!) 調査メモ

- 対象: [egoist/mygo](https://github.com/egoist/mygo) / サイト <https://mygo.egoist.dev/>
- 対象バージョン: `github.com/egoist/mygo v1.0.0-beta.16`（2026-12-25）。`@latest` は正式版の v0.11.1 になるので、1.0 を使うにはバージョンを明示する
- 一次資料: モジュール同梱の `docs/`（サイトの `/docs` はこの markdown から生成されている。`website/README.md` 参照）。
  手元では `go list -m -f '{{.Dir}}' github.com/egoist/mygo` で場所が分かる。
- サイトには LLM 向けの `/llms.txt`・`/llms-full.txt` があり、各ページの URL に `.md` を付けると markdown 版が取れる。
- 読む順の目安: `docs/getting-started.md` → `docs/ui/README.md` → 使う部品の `docs/ui/<部品>.md`（1 部品 1 ページ、プレビュー付き）。`docs/architecture.md` は数千行あり、OS ごとの実装を調べるとき用。書き方の決まりは `ui/doc.go` と、エージェント向けの手引き（`go tool mygo skills get maintenance` で読める）が一番まとまっている。

## 一言でいうと

Go でデスクトップアプリを作るフレームワーク。1 つのウィンドウに次のどちらかを表示する（1 つのアプリで混在もできる）。

| 種類 | 中身 | 必要なもの |
|---|---|---|
| **Native UI** | package `ui` で Go だけで書く。MyGo 自身が GPU に描く（macOS: Metal / Windows: Direct3D 11 / Linux: Vulkan）。HTML/JS/webview なし | Go のみ（Linux は GTK 4.14 以上） |
| **Web page** | OS の webview（WKWebView / WebKitGTK / WebView2）で表示。フロントは Vite + TS。Go のメソッドを `mygo.Bind` で公開すると型付き TS クライアントが生成される | Go + Bun（+ Linux は WebKitGTK 6.0、Win10 は WebView2 Runtime） |

特徴（README から）:

- **Pure Go / cgo なし**（OS API は `ebitengine/purego` 経由）なので、どのマシンからでも全プラットフォーム向けにクロスビルドできる
- 成果物は数 MB の単一バイナリ。メモリ・CPU の消費が少ないことを重視
- デスクトップ API: ウィンドウ、メニュー、トレイ、ダイアログ、通知、グローバルショートカット、ディープリンク、ファイル関連付け、ファイル監視、secrets など
- 配布: .app/.dmg、Windows インストーラー、.deb、.rpm、PKGBUILD、署名・公証、差分の自動アップデート（Sparkle 風）
- Native UI はブラウザ向けにも動かせる（WebAssembly + WebGL 2。`mygo dev -web`）

対象はデスクトップ（macOS / Windows / Linux）とブラウザ。iOS / Android 向けにも作れる（`docs/mobile/`。未検証）。

## 必要環境

- Go **1.27.3 以上**（`go.mod` の `go 1.27.3`）
- Native UI だけなら Go 以外は不要。Linux では GTK 4.14 以上が要る（Ubuntu 24.04 以降の `libgtk-4-1`）。無いと起動時に終了する
- Web フロントを使うなら [Bun](https://bun.sh)（`bunx mygo-cli init`）
- `go tool mygo doctor` で環境チェックができる

## Native UI の書き方

### 基本形

```go
import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func view() { // ウィンドウを開くときに 1 回だけ動く
	n := ui.NewSignal(0) // 変わる値は signal に入れる
	ui.Column().Style(s.Size(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(12)).Children(func() {
		ui.Textf("%d", n).Style(s.FontSize(40), s.FontWeight(s.Bold)) // signal を渡した所だけが更新される
		ui.PrimaryButton("Increment").OnClick(func() { n.Update(func(v int) int { return v + 1 }) })
	})
}

func main() {
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{Title: "Counter", Width: 320, Height: 240, Content: ui.View(view)})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
```

- **view は 1 回だけ動く**（retained mode。SolidJS 2 に近い）。要素は残り続け、変わった signal を読んでいる所だけが更新される
- プロパティには値か、signal・memo・関数を渡す。**値を渡すと最初の表示のまま変わらない**（`ui.Text(fmt.Sprint(n.Get()))` は誤り、`ui.Textf("%d", n)` か `ui.Text(func() string { ... })` が正しい）
- 見た目は `style` パッケージの属性を `.Style(...)` に渡す。`s.Of(...)` でまとめて使い回せる。色は `s.Palette.TextMuted` などを使うとテーマに追従する。ホバーなどの状態は `s.Hover(...)` / `s.Checked(...)` に書く
- 入力の部品は signal を受け取る: `ui.TextInput(name)`、`ui.Checkbox(done, "label")`。イベントは `OnClick` / `OnSubmit` / `OnKey` などのコールバック
- **変わる構造に普通の `if` / `for` は使えない**。出し分けは `ui.Show`、並びは `ui.For`（長ければ `ui.List`）、`switch` で書きたいときは `ui.Dynamic` / `ui.DynamicOn`。変わらない並びなら `for` でよい
- 派生する値は `ui.NewMemo`、値の変化に合わせて何かをするのは `ui.Watch`
- 部品だけのメソッド（`Placeholder`、`OnSubmit` など）は、`Style` や `Label` より **先に** 呼ぶ（後者は共通の `ui.Element` を返すため）

### 別 goroutine からの状態変更

signal はメインスレッドのもの。view の中で `c := ui.Current()` を取っておき、goroutine からは `c.Post` で渡す（窓を持っているなら `win.Update` でもよい）。

```go
c := ui.Current()
go func() {
	got, err := fetchItems()
	c.Post(func() { items.Set(got); failed.Set(err != nil) })
}()
```

- goroutine の中で `Get` もしない。必要な値は始める前に読んで渡す
- 引数が変わるたびに取り直す・取り消す・失敗を出す、まで要るなら `ui.NewAsync` と `ui.Loading` / `ui.Errored`（`docs/ui/data.md`）
- 時計は `c.After(d, fn)`。1 回だけ呼ばれるので、続けるなら fn の中でもう一度予約する

### 書くときの決まり

- signal を書くのは **イベントのコールバックか `Watch` の apply の中だけ**。view の本体や `Effect` では書かない
- `==` で比べられない値（スライスなど）は `ui.NewSignalFunc(v, equal)`。`equal` が nil なら `Set` のたびに知らせる
- `ui.Element` は要素がある限り使えるので、変数に持っておいて `Focus()` などを呼べる
- `Draw` は signal を追跡しない。`Peek` で読み、`ui.Effect` から `Repaint()` を頼む（[`examples/customwidget`](../../../examples/customwidget)）
- 間違いは `go tool mygo vet <dir>` と、テストの `tt.Untracked()` / `tt.OwnedWrites()` / `tt.StaticEffects()` / `tt.DisposedMemos()` で見つかる。このリポジトリでは `internal/uitest.Check` でまとめて確かめる

### テスト（ウィンドウ無し）

`ui.NewTester(view, w, h)` でウィンドウ無しに view を動かせる。`go test` だけで UI のテストができるのが大きい。

```go
tt := ui.NewTester(view, 320, 240)
tt.Click("Increment")        // テキスト or Label で要素を探してクリック
tt.Type("hello")             // フォーカス中の入力に文字を入力
tt.Key(0, ui.KeyEnter)
tt.HasExactText("1")         // 完全一致。HasText は部分一致
tt.Frame()                   // c.Post で届いた分を流し、1 フレーム進める
tt.Advance(time.Second)      // テスター独自の時計を進める（sleep しない）
img := tt.Image()            // 最後のフレームを *image.RGBA で取れる → スナップショット
```

- goroutine を使う読み込みも、**同期の実装に差し替えずに** テストできる。結果が出るまで `tt.Frame()` を繰り返す（`internal/uitest.WaitText`）
- 同じテストを実ウィンドウで回す仕組みは無い。実ウィンドウで試すなら automation プラグイン（下の plugins）で別に E2E を書く

Tester の機能一覧、automation の使い方、スクリーンキャプチャは [mygo-testing.md](./mygo-testing.md)。

### コンポーネント

docs/ui/ に 1 コンポーネント 1 ページで揃っている。おおまかに以下がある。

- 基本: Text, Button, Link, Toggle, Checkbox, Switch, Radio, Select, Slider, Stepper
- 入力: TextInput, NumberInput, DecimalInput, SearchField, Combobox, Autocomplete, TokenField, リッチテキストエディタ
- コード: Code editor（Zed 風、マルチカーソル・折りたたみ・補完）, Diff viewer
- コレクション: List（仮想化）, Table, Tree, Outline, GridView
- その他: Markdown 表示（ストリーミング対応）, Calendar/Date/Time input, Color picker, Chart, Dialog/Popover/Toast/Tooltip, Tabs/Sidebar/Split（`Collapsed` で畳める）, Router（ページ遷移）, WebView 埋め込み, Video
- 描画系: Canvas 描画, シェーダー（Go 構文）, アニメーション / トランジション / スプリング
- 無い部品は自分で作れる（見た目の無い `*Base`、`Draw` と Painter、`OnPointer` などの入力）: [mygo-custom-widgets.md](./mygo-custom-widgets.md)
- アクセシビリティ（スクリーンリーダー対応）、RTL、i18n、インスペクター

## plugins

`github.com/egoist/mygo/plugins/...` にある公式のもの（`docs/plugins.md`）。Web ページ向けは Go 側を `mygo.Use` で登録し、JS 側を npm から入れる。Native UI 向けはパッケージを import して view の中で使うだけ（`mygo.Use` 不要）。

| plugin | 内容 |
|---|---|
| Automation | 別プロセス（E2E テスト・エージェント）から動いているアプリを操作する Unix ソケット。要素の木、操作、入力、メニュー、PNG キャプチャ。リリースビルドには入らない |
| Terminal | Native UI のターミナル（Ghostty のエミュレータ） |
| Glass | Native UI で macOS の Liquid Glass（どの OS でも） |
| Loading | loading.dev の 29 種のローディング表示 |
| Game | 固定ステップのゲームループ、入力、2D カメラ、ゲームパッド |
| Updater | Sparkle 風の自動アップデート画面（Native UI でも Web でも） |
| Render | Native UI の view を動画にする |
| Screen capture / Audio Capture | 画面や他のアプリの窓、マイクとシステムの音を取る |
| Lottie / SF Symbols | Lottie のアニメーション、Apple の SF Symbols（macOS） |
| PermissionFlow | OS の権限の確認と、許可してもらう案内 |
| Fetch / WebSocket / SQLite / Watch | Web ページ向け。CORS 無しの fetch、ヘッダ付き WebSocket、SQLite（cgo 無し）、ファイル監視 |

## CLI (`mygo`)

`cmd/mygo` が CLI。`go get -tool github.com/egoist/mygo/cmd/mygo` で go.mod の tool として固定し、`go tool mygo ...` で実行するのが推奨。

| コマンド | 内容 |
|---|---|
| `mygo init [-template native] <dir>` | プロジェクト雛形を作る。native なら Go モジュールだけ（main.go / main_test.go / mygo.json / resources/icon.png） |
| `mygo dev [dir]` | 開発用アプリをビルドして起動し、`.go` や設定の変更でリビルド・再起動（live reload）。**再起動なのでアプリの状態は消える**。コンパイルに失敗したら動いている方を残す。ターミナルで `r` + Enter で手動の再ビルド。`-web` でブラウザ版 |
| `mygo build [dir]` | パッケージ化。macOS なら `.app` と `.dmg`、Linux なら `.deb` / `.rpm` / `.tar.gz` など。`-platform darwin/universal,windows/amd64,linux/amd64` でクロスビルド。`-debug` でインスペクターなど開発用の機能を残す |
| `mygo generate` | Web フロント用の TS クライアント生成 |
| `mygo doctor` | 環境チェック |
| `mygo vet [dir]` | Go の vet に加えて、signal の使い間違い（view の本体での `Get`、goroutine での読み書きなど）を検査する（上の「書くときの決まり」）。渡したディレクトリのパッケージだけを見る |
| `mygo skills` | エージェント向けの手引き（`automation` / `maintenance` / `native-modules`）を表示する。`mygo install-skills [dir]` は、それを読むよう案内する skill をプロジェクトに入れる |
| `mygo i18n check` / `mygo native ...` | 翻訳の検査 / ネイティブモジュールの作成とビルド（未使用） |
| `mygo keygen` | アップデート署名用の鍵生成 |

設定ファイル:

- `mygo.json` か `mygo.config.ts` の **どちらか一方**（両方は不可）。項目は同じ（`name` / `identifier` / `version` / `out` / `macos.infoPlist` など）。
- `mygo init -template native` は `mygo.json`（読むのに JS の実行環境が要らない）、Web の雛形は `mygo.config.ts` を作る。Native UI なら無くても動く（[mygo-examples.md](./mygo-examples.md) の 6）。

### 開発中の道具

- **インスペクター**: 開発ビルドの窓で `F12`、または `Alt+Cmd+I`（macOS）/ `Ctrl+Shift+I`（ほか）。Chrome の DevTools 風に、要素の木（`Key` や `Label` 付き）、スタイル・ボックス、要素を指して選ぶピッカー、フレームの時間（Performance）、問題（`Key` の重複など）が見られる。`go build` のバイナリにも入る（`-tags mygo_noinspector` で外す）。`mygo build` のリリースでは外れる。
- 遅いフレームのログ: 環境変数 `MYGO_FRAME_STATS=1`（8 ms 超。`all` で全部）。
- 目安の性能: かかる時間は要素の数でなく **変わった所の数** で決まる。`docs/ui/performance.md` によると、3,000 行（仮想化なし）のうちラベル 1 つの変更が 0.11 ms、入力欄への 1 打鍵が 6 µs、3,000 行を最初に作るのが 9.3 ms（Apple M5）。長い並びは `ui.List` などの仮想化された部品を使う。

## Web page 版（今回は未検証）

```go
type Greeter struct{}
// Greet returns a greeting.
func (Greeter) Greet(name string) string { return "Hello, " + name }

func main() {
	mygo.Bind(Greeter{})
	mygo.App.WhenReady(func() { mygo.NewWindow(mygo.WindowOptions{Title: "Hello", URL: "/"}) })
	if err := mygo.App.Run(); err != nil { log.Fatal(err) }
}
```

```ts
import { Greeter } from "./mygo"; // 生成される
document.body.textContent = await Greeter.greet("Ada");
```

- `mygo.NewEvent[T]("name")` で型付きイベントを送れる。チャネルで値をストリームすることもできる
- `bunx mygo-cli init my-app && bun run dev` で始める（Bun が必要）

## 使い分けの目安（公式の説明）

- Native UI: ツール、設定画面、インスペクター、ユーティリティ、すぐ起動してほしいアプリ
- Web page: リッチなドキュメント、既存の Web コードの流用、ブラウザにしかできないこと

## 関連

- examples と agent-history を作って分かったこと: [mygo-examples.md](./mygo-examples.md)
- テストの仕方とスクリーンキャプチャ: [mygo-testing.md](./mygo-testing.md)
- 部品を自作する方法: [mygo-custom-widgets.md](./mygo-custom-widgets.md)
- 長い本文をコードエディタで表示する: [mygo-code-editor.md](./mygo-code-editor.md)
- ほかのフレームワークとの比較: [nsgo.md](./nsgo.md)、[guigui.md](./guigui.md)
