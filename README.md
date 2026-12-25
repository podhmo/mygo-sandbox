# mygo-sandbox

[mygo](https://mygo.egoist.dev/)（Go でデスクトップアプリを作るフレームワーク）を試すためのリポジトリ。

## 必要なもの

- Go 1.27.3 以上
- Linux では GTK 4.14 以上（Ubuntu 24.04 以降なら `sudo apt install libgtk-4-1`）。`go test ./...` だけなら不要

mygo は 1.0.0 のベータ版（v1.0.0-beta.16）を使っている。`@latest` は 0.x になるので、上げるときはバージョンを明示する。

## 中身

| パス | 内容 |
|---|---|
| [`examples/`](examples) | native UI の小さな例: `counter`（最小）、`todo`（入力・リスト）、`async`（goroutine からの更新と時計）、`customwidget`（mygo に無い部品を自作する: つまみ、ヒートマップ、ToggleBase のチップ） |
| [`apps/agent-history/`](apps/agent-history) | Claude Code / Codex / Devin / OpenCode の過去のセッションを一覧して読むビューア。マスキング、マークダウンでのコピーに対応 |
| [`apps/agent-history/nsgo/`](apps/agent-history/nsgo) | 同じビューアの UI を [nsgo](https://github.com/oneo-me/nsgo) の `ui` 部品で書き直したもの（元の機能はひととおり） |
| [`apps/agent-history/guigui/`](apps/agent-history/guigui) | 同じビューアの UI を [guigui](https://github.com/guigui-gui/guigui) で書き直したもの（プロトタイプ） |
| [`docs/sketch/ja/`](docs/sketch/ja) | 調査メモ（下記） |

## 使い方

```sh
go run ./examples/counter
go run ./apps/agent-history
go test ./...                          # ウィンドウを開かずに UI もテストする
go tool mygo dev apps/agent-history    # live reload で開発
go tool mygo build apps/agent-history  # .app / .dmg を作る
```

## 調査メモ

- [mygo.md](docs/sketch/ja/mygo.md): mygo の概要と書き方（1.0 ベータ）
- [mygo-examples.md](docs/sketch/ja/mygo-examples.md): examples やアプリを作って分かったこと（v0.7.4 での記録）
- [mygo-testing.md](docs/sketch/ja/mygo-testing.md): mygo のテストの仕方（Tester と automation プラグインでの実ウィンドウ E2E）とスクリーンキャプチャ。nsgo との比較（v0.7.4 での記録）
- [mygo-custom-widgets.md](docs/sketch/ja/mygo-custom-widgets.md): mygo に無い部品の作り方（Draw・入力・base・アクセシビリティ）と、作って動かした記録（v0.7.4 での記録。1.0 との対応表付き）
- [mygo-v1.md](docs/sketch/ja/mygo-v1.md): mygo 1.0 beta の調査メモ（0.x との違い、長い本文の表示、はまりどころ、計測、このリポジトリを移した記録）
- [guigui.md](docs/sketch/ja/guigui.md): guigui（Ebitengine 上の GUI フレームワーク）の調査と agent-history の試作。mygo / nsgo との比較

