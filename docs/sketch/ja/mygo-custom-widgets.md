# mygo のカスタム widget の作り方

mygo に無い部品をどう作るかと、実際に作って動かした記録。例は [`examples/customwidget/`](../../../examples/customwidget)。

- 環境: Ubuntu 24.04 (amd64), Go 1.27.5, mygo v1.0.0-beta.16、Xvfb
- 日付: 2026-12-25
- 一次資料（モジュール同梱の `docs/ui/`）: `custom-widgets.md`（入口）, `drawing.md`（Painter）, `input.md`, `accessibility.md`, `text-input-client.md`（自前のテキスト編集）, `shaders.md`

## widget は、要素を作って返すただの関数

インターフェースを実装して登録するものではない。組み込みの `ui.Button` や `ui.Slider` と同じ形の関数を書く。

```go
func Knob(v *ui.Signal[float64], label string) ui.Element
```

- **関数は部品を作るときに 1 回だけ動く**。部品だけが持つ状態は、関数の中の変数（表示に関係しないもの）か signal（表示に関係するもの）に置けばそのまま残る。
- 呼ぶ側と共有する値は signal で受け取る。
- 自作の部品も、Tab でのフォーカス移動、Tester、automation、インスペクターで組み込みの部品と同じに扱われる。

使う材料は次の層に分かれる。**上の層で足りるなら上で作る** 方が短く、キーボードやアクセシビリティも揃う。

| 層 | 使うもの | 用途 |
|---|---|---|
| 1. 組み合わせる | `ui.Box/Row/Column` と `style`、既存の部品 | 見た目の組み合わせで済むもの |
| 2. 見た目の無い base | `ButtonBase`, `ToggleBase`, `CheckboxBase`, `SliderBase`, `TabsBase`, `SelectBase`, `MenuBase`, `ComboboxBase`, `PopoverBase`, `DialogBase`, `TextInputBase` など | 振る舞いは既存のまま、見た目だけ自分で作る（Web の headless UI に当たる） |
| 3. 自分で描く | `Element.Draw` と `*ui.Painter` | 円弧、升目、波形など |
| 4. 自分で入力を受ける | `OnPointer`, `OnPointerMove`, `OnHover`, `OnClick`, `OnKey`, `OnScroll` | 独自の操作 |
| 5. 外に伝える | `SetChanged()`、`Role/Label/Value/Range/Step` | 呼ぶ側の `OnChange` と支援技術 |
| その先 | `Measure` / `Placer`（自前の寸法と配置）、`TextInputClient`（自前のテキスト編集と IME）、シェーダー | エディタ、ゲーム的な描画 |

## 書き方の要点

### 見た目は `BaseStyle` と状態の属性で

```go
var chipStyle = s.Of(
	s.Padding(4, 12), s.Radius(999),
	s.Hover(s.Background(s.Palette.SurfaceHover)),
	s.Checked(s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText)),
)

func Chip(on *ui.Signal[bool], text string) ui.Element {
	return ui.ToggleBase(on).BaseStyle(chipStyle).Children(func() { ui.Text(text) })
}
```

- 部品の既定の見た目は `Style` でなく **`BaseStyle`** に渡す。呼ぶ側が `.Style(...)` で上書きできる。
- ホバーやオンの見た目は `if` で分けず、`s.Hover(...)` / `s.Checked(...)` に書く。

### 描く: `Draw` は signal を追跡しない

```go
box.Draw(func(p *ui.Painter, r ui.Rect) {
	p.StrokePath(arc(cx, cy, radius, 0, float32(v.Peek())), 5, s.Palette.Accent)
})
ui.Effect(func() {
	v.Get()       // ここで追跡して
	box.Repaint() // 変わったら描き直しを頼む
})
```

- `Draw` の中では `Peek` で読む。`Effect` を忘れると、値が変わっても絵が変わらない。
- ホバーや押下は `p.Hovered()` / `p.Pressed()` で分かり、変われば自動で描き直される。
- 色は `s.Palette.X` をそのまま渡せて、テーマに追従する。色を混ぜたいときは `p.Theme()` の実際の色を使う。
- 枠線は `p.Border(r, color, width, radius)`。幅と角丸の順を間違えやすい。
- **`ui.Path` に円弧の命令は無い**。`Circle` を `Trim(from, to)` で切り取るか、短い線分でつなぐ（Knob は後者）。
- 動くものは `p.Now()` から計算し、`p.AnimationFrame()` を呼ぶ。

### 入力: コールバックで受ける

- **ドラッグ**: `OnPointer` の `PointerPress` で座標を覚え、`PointerMove` で差分を取る。押している間は、要素の外に出ても届く。`PointerCancel` でも終わらせる。
- **`OnClick` は座標をくれない**。升目のようにどこを押したかが要るなら、`PointerPress` で覚えて `OnClick` で使う。Enter や Space でも `OnClick` は呼ばれるので、使った後は消す。
- **キー**: `Focusable()` を付け、`OnKey(func(ev ui.KeyEvent) bool)` で処理したら `true` を返す。
- **ホバー中の位置**: `OnPointerMove(x, y)` で受け、`OnHover(false)` で消す。

### 組み込みと同じに見せる

- 利用者の操作で値が変わったときだけ `box.SetChanged()` を呼ぶ。呼ぶ側の `OnChange` に届く。
- `Role(ui.RoleSlider)` と `Label`、`Range(lo, hi, v)`、`Step`、`Value` を付けると、支援技術には slider として渡る。**支援技術の increment / decrement は矢印キーとして届く** ので、`OnKey` で矢印を受けていれば別の処理は要らない（E2E で 0.55 → 0.6 になるのを確かめた）。
- 自分の形のフォーカスリングを描くなら `FocusRing(false)` にして、`box.FocusVisible()` のときに `p.FocusRing(r, radius)`。
- goroutine や購読を始めたら `ui.OnCleanup` で止める。

## 作った例

| 部品 | 層 | 内容 |
|---|---|---|
| `widget.Knob` | 3, 4, 5 | 円形のつまみ。上下のドラッグ、矢印・Home・End。支援技術には slider |
| `widget.Heatmap` | 3, 4, 5 | GitHub の contributions のような週×曜日の升目。升目は描くだけで、座標から計算してホバーとクリックを判定する |
| `widget.Chip` | 2 | `ToggleBase` に丸いタグの見た目を付けただけ |

```sh
go run ./examples/customwidget
go test ./examples/customwidget                              # ウィンドウ無し
SNAPSHOT=/tmp/cw.png go test -run Snapshot ./examples/customwidget
go test -tags e2e ./examples/customwidget                    # 実ウィンドウ
go tool mygo vet examples/customwidget/widget
```

Tester、`-race`、`mygo vet`、Xvfb での E2E はどれも通った。スクリーンリーダーで実際に読ませてはいない。

### 分かったこと

- 文字を持たない部品には **`Label` を付ける**。Tester で探せて、支援技術向けの名前にもなる。
- 描くだけの升目は要素ではないので、テストでも座標で操作する。箱の位置は `tt.Find` や automation の `bounds` で取る。
- 部品の下に値の文字を置くと、数字の幅で隣の部品が揺れる。文字を含む列に `s.Width` を付けて固定した（隣が動かないことをテストで確かめている）。

## まだ試していないもの

- `Placer` / `Measure`、`TextInputClient`、シェーダー
- 自前のオーバーレイ（`docs/ui/overlays.md`）
- Game プラグイン（固定ステップのループ、2D カメラ、ゲームパッド）
