// Package widget は mygo に無い部品を自前で作る例。
//
// mygo のカスタム widget は「新しい型を実装して登録する」ものではなく、
// 既存の要素（ui.Box など）を組み立てて返す関数として書く。関数は部品を
// 作るときに 1 回だけ動く。値は signal で受け取り、要素の上に Painter で
// 絵を描き（Draw）、入力はコールバック（OnPointer / OnKey / OnClick）で受け、
// 値を変えたら SetChanged で呼ぶ側の OnChange に伝える。
package widget

import (
	"fmt"
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Knob の回る範囲。下を空けた 270 度（7 時半から 4 時半まで時計回り）。
const (
	knobStart = 0.75 * math.Pi // 135 度（画面座標なので y は下向き）
	knobSweep = 1.5 * math.Pi  // 270 度
)

// Knob は v（0〜1）を回して変えるつまみ。mygo の Slider に当たるものの
// 円形版で、mygo 自身には無い。
//
//   - 上下にドラッグすると変わる（上で増える）。150 DIP で 0 から 1 まで
//   - フォーカス中は矢印キーで 0.05 ずつ、Home / End で端まで
//   - 支援技術には Slider として見える（Role / Label / Range / Step）
//
// 返した要素の OnChange は、利用者の操作で値が変わったときに呼ばれる
// （アプリが v を Set したときには呼ばれない）。
func Knob(v *ui.Signal[float64], label string) ui.Element {
	const size, step = 64, 0.05

	box := ui.Box().
		BaseStyle(s.Of(s.Size(size), s.Cursor(s.CursorResizeNS))).
		Focusable().
		FocusRing(false). // 四角いリングでなく、円のリングを自分で描く
		Role(ui.RoleSlider).
		Label(label).
		Range(0, 1, v).
		Step(step).
		Value(func() string { return fmt.Sprintf("%.0f%%", v.Get()*100) })

	set := func(to float64) {
		to = min(max(to, 0), 1)
		if to != v.Peek() {
			v.Set(to)
			box.SetChanged()
		}
	}

	// 押している間は、ポインタが要素の外に出ても PointerMove が届く。
	dragging, lastY := false, float32(0)
	box.OnPointer(func(ev ui.PointerEvent) {
		switch ev.Kind {
		case ui.PointerPress:
			dragging, lastY = ev.Button == 0, ev.Y
		case ui.PointerMove:
			if dragging {
				set(v.Peek() - float64(ev.Y-lastY)/150)
				lastY = ev.Y
			}
		case ui.PointerRelease, ui.PointerCancel:
			dragging = false
		}
	})
	box.OnKey(func(ev ui.KeyEvent) bool {
		if ev.Mods != 0 {
			return false
		}
		switch ev.Key {
		case ui.KeyUp, ui.KeyRight:
			set(v.Peek() + step)
		case ui.KeyDown, ui.KeyLeft:
			set(v.Peek() - step)
		case ui.KeyHome:
			set(0)
		case ui.KeyEnd:
			set(1)
		default:
			return false
		}
		return true
	})

	// Draw は signal を追跡しない。Peek で読み、変わったら Effect から描き直しを頼む。
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		value := float32(v.Peek())
		accent := s.Palette.Accent
		if p.Pressed() {
			accent = s.Palette.AccentPressed
		} else if p.Hovered() {
			accent = s.Palette.AccentHover
		}
		cx, cy := r.X+r.W/2, r.Y+r.H/2
		radius := r.W/2 - 6
		p.StrokePath(arc(cx, cy, radius, 0, 1), 5, s.Palette.Border)
		if value > 0 {
			p.StrokePath(arc(cx, cy, radius, 0, value), 5, accent)
		}
		// 中の円と、今の値を指す線
		p.FillPath((&ui.Path{}).Circle(cx, cy, radius-8), s.Palette.Surface)
		a := knobStart + knobSweep*float64(value)
		x := cx + (radius-12)*float32(math.Cos(a))
		y := cy + (radius-12)*float32(math.Sin(a))
		p.StrokePath((&ui.Path{}).MoveTo(cx, cy).LineTo(x, y), 3, s.Palette.Text)
		if box.FocusVisible() {
			p.FocusRing(r, r.W/2)
		}
	})
	ui.Effect(func() {
		v.Get()
		box.Repaint()
	})
	return box
}

// arc は Knob の円弧のうち from から to（0〜1）の部分。ui.Path に円弧の
// 命令は無い（Circle は閉じた円だけ）ので、短い線分でつなぐ。
func arc(cx, cy, r, from, to float32) *ui.Path {
	var p ui.Path
	const n = 48
	for i := 0; i <= n; i++ {
		f := from + (to-from)*float32(i)/n
		a := knobStart + knobSweep*float64(f)
		x, y := cx+r*float32(math.Cos(a)), cy+r*float32(math.Sin(a))
		if i == 0 {
			p.MoveTo(x, y)
		} else {
			p.LineTo(x, y)
		}
	}
	return &p
}
