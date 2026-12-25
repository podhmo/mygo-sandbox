# mygo のテストの仕方とスクリーンキャプチャ

ウィンドウを開かないテスト、実ウィンドウでの E2E、窓の見た目を画像にする方法のまとめ。最後に [nsgo](./nsgo.md) との違いを書く。

- 環境: Ubuntu 24.04 (amd64), Go 1.27.5, mygo v1.0.0-beta.16、Xvfb
- 日付: 2026-12-25
- 一次資料: モジュール同梱の `docs/ui/testing.md`, `docs/plugins/automation.md`, `docs/native.md`（Testing）, `docs/plugins/screencapture.md`

## 使い分け

| 確かめたいこと | 使うもの |
|---|---|
| view の表示と操作 | `ui.NewTester`。`go test` の中で動き、GTK もディスプレイも要らない |
| ダイアログ・通知・窓を出すコード | `apptest`。偽のデスクトップでアプリのコードを動かす（ドキュメントで読んだだけで、試していない） |
| ビルドしたアプリ全体 | automation プラグイン。別プロセスからソケットで操作する |

同じテストを Tester と実ウィンドウの両方で回す仕組みは無い。普段は Tester、起動や配線の確認だけ E2E にするのがよい。

## ウィンドウ無し: `ui.NewTester`

```go
tt := ui.NewTester(view, 320, 240)
if err := tt.Click("Increment"); err != nil { // 文字か Label で探す
	t.Fatal(err)
}
if !tt.HasExactText("1") {
	t.Errorf("texts=%q", tt.Texts())
}
```

- **探し方**: `Click` / `Find` / `Focus` は表示文字列か `Label` の **完全一致**。同じ文字が複数あるときは、押せるもののうち最初を押す。`HasText` は **部分一致** なので、数字などは `HasExactText` で確かめる。Role で探すなら `AccessByRole(ui.RoleButton, "More")`
- **ポインタ**: `ClickAt(ui.Point{...})`、`Press` / `MoveTo` / `Release`、`Drag(from, to)`、`Scroll`、`Wheel`、`DropFiles`
- **キーボード**: `Type`（文字）、`Key(mods, key)`（ショートカット）、`Compose`（IME の変換中の文字）、`Command("copy")`（編集メニュー）
- **メニュー**: `RightClick("…")` → `Menu()` で一覧 → `ChooseMenuItem("Move to", "Archive")`
- **窓と環境**: `Resize`、`SetScale`、`SetDark`、`SetLocale`、`SetDirection`。最初のフレームから効かせるなら `NewTesterWith` の `TesterOptions`
- **読み出し**: `Texts`、`Clipboard`、`OpenedURLs`、`AccessAll`、`Image`、`Stats`（作った・描いた要素の数）

### 時計と goroutine

- 時計は Tester 独自のもので、`tt.Advance(d)` で進める。`c.After` やアニメーションは sleep せずに試せる。view の側も `time.Now()` でなく `c.Now()` を使う。
- goroutine が `c.Post` で渡した結果は `tt.Frame()` で反映される。goroutine の処理そのものは実時間で動くので、**結果が出るまで `Frame` を繰り返す**。このリポジトリでは `internal/uitest.WaitText` にしてある。読み込みを同期の実装に差し替える必要は無い。

### signal の使い間違いを見つける

コンパイルは通り、「表示が更新されない」という形でしか現れない間違いを、Tester が数えてくれる。`internal/uitest.Check` で全テストの最後に確かめている。

| 関数 | 見つかるもの |
|---|---|
| `Untracked()` | view の本体で `Get` した（その後の変化に追従しない） |
| `OwnedWrites()` | view の本体や `Effect` の中で `Set` した |
| `StaticEffects()` | どの signal も読まず、二度と動かない `Watch` / `Effect` |
| `DisposedMemos()` | 作った view が終わった後に使われた memo |

`t.Parallel` を使うテストは、最初に `ui.TakeTurn(t)` を呼ぶ（signal のグラフがプロセスで 1 つのため）。

### クリップボードは `c.WriteClipboard` を使う

| 書き込み方 | Tester の中での結果 |
|---|---|
| `c.WriteClipboard(text)` | `tt.Clipboard()` で読める |
| `mygo.Clipboard.WriteText(text)` | **返ってこない**（3 秒待って確認）。アプリのメインループを待つため |

`tt.Clipboard()` に残るのは最後の値だけなので、コピーのたびに確かめる。

## 実ウィンドウ: automation プラグイン

動いているアプリを、別プロセスから Unix ソケット（改行区切りの JSON）で操作する。macOS / Linux / Windows で同じ。

```go
import _ "github.com/egoist/mygo/plugins/automation"
```

```sh
go build -o app .
MYGO_AUTOMATION=/tmp/app.sock ./app
```

- `mygo build` のリリースビルドには、import していても入らない（`-debug` なら残る）。素の `go build` には入るので、このリポジトリでは `e2e` の build tag で分けている
- `MYGO_AUTOMATION` を渡さなくても、`mygo-automation list` / `open --pid` で後から見つけてつなげる（`mygo-automation` は同梱の CLI。使い方は `mygo-automation skills`）

| メソッド | 内容 |
|---|---|
| `windows` | 窓の一覧 |
| `tree` | 最後のフレームの要素（スクリーンリーダーが見るもの）。`id`, `role`, `key`, `label`, `value`, `bounds`, `states`, `actions` など。レイアウトだけの Row / Column は出ない |
| `act` | 要素への操作（`press`, `focus`, `setValue`, `increment`, `scrollIntoView` など）。`id` か `key` で指す |
| `input` | OS の入力と同じ経路で `click` / `pointerDown` / `wheel` / `key`（`CmdOrCtrl+A`）/ `text` を送る |
| `menu` | メニューバーの項目を選ぶ |
| `trays` / `trayMenu` / `tray` | トレイの一覧と操作 |
| `capture` | 窓の PNG（base64） |
| `eval` | Web ページの窓で JS を動かす |
| `idle` | 窓が落ち着くまで待つ。動き続けるスピナーなどでは返らないので `timeout`（ms）を付ける |

### 書くときの要点

`examples/counter/e2e_test.go` と `examples/customwidget/e2e_test.go` を書いて分かったこと。どちらも Xvfb で 4 回続けて通った。

1. **テストで探す要素には `Key` を付ける**。`id` はフレームごとに変わりうる。
2. **ソケットは窓より先に開く**。つないだら、`windows` に `visible` な窓が出るまで待つ。
3. **`tree` を読む前に `idle` を呼ぶ**。`tree` は最後に描いたフレームを返す。`act` は間を空けずに続けて送っても失われない。
4. **終了にメニューの Quit を使わない**。Linux と Windows の窓には、アプリが `App.SetMenu` で付けない限りメニューバーが無く、`window has no menu bar` になる。シグナルで終わらせる。
5. ソケットのパスは短くする（macOS は 104 バイトまで）。`t.TempDir()` の深いパスは避ける。
6. 描くだけの部分（自作 widget の升目など）は要素ではないので、`bounds` から計算した座標に `input` を送る。
7. CI やコンテナでは `xvfb-run` で動く。

隠れた窓や最小化した窓でも、`act` / `tree` / `capture` はその場でフレームを作って今の状態を返す、とドキュメントにある（未確認）。

## スクリーンキャプチャ

自分の窓の中身は mygo が自分で描いているので、**画面収録の権限なしで** 画像にできる。

| 方法 | どこで | 何が撮れるか |
|---|---|---|
| `tt.Image()` | Tester | 最後のフレーム（`*image.RGBA`） |
| `ui.Render(view, w, h, scale)` | どこでも | view を 1 フレームだけ描いた画像。窓は要らない |
| `win.CapturePage()` | 動いているアプリの中 | 窓の内容の PNG。埋め込んだ WebView の部分は穴になる |
| `webView.CapturePage()` | 同上 | 埋め込んだ WebView のページだけ |
| automation の `capture` | 別プロセス | 窓の内容の PNG |
| `plugins/screencapture` | 動いているアプリの中 | **画面全体や他のアプリの窓**。静止画と録画。OS の機能を使うので権限が要り、Linux では毎回ユーザーが選ぶ |

動かして確かめたのは `tt.Image`、`ui.Render`、automation の `capture`。ほかはドキュメントより。

逆に自分の窓を撮らせたくないときは `win.SetContentProtection(true)`。

動画にするなら `plugins/render`、カメラは `plugins/camera`、マイクとシステムの音は `plugins/audiocapture` がある（いずれも未使用）。

## nsgo との違い

| | mygo | nsgo |
|---|---|---|
| 同じテストを実ウィンドウで | できない。E2E は別に書く | `go tool nsgo test -target macos` で同じテストが走る |
| 要素の探し方 | 文字か `Label` の完全一致、Role。E2E は `key` | `text:` / `id:` / `label:` のセレクタ。部分一致、正規表現、入れ子ができる |
| 非同期の待ち合わせ | `tt.Frame()` を自分で繰り返す | `app.WaitFor` / `WaitUntil` がある |
| signal の使い間違いの検出 | `Untracked` などと `mygo vet` | 調べていない |

## まだ試していないもの

- `apptest`、`plugins/screencapture`、`mygo-automation` の CLI
- macOS と Windows での E2E
