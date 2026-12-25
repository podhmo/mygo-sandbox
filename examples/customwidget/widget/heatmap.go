package widget

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Heatmap は GitHub の contributions のような、週ごとの列に 7 日を並べた
// 升目。mygo の chart パッケージにも無い。
//
// 升目は要素ではなく Painter で描くだけなので、どの升目の上にポインタが
// あるか、どの升目を押したかは、イベントの座標から自分で計算する（hit test）。
//
//   - values[i] は 0〜1。i = 週*7 + 曜日
//   - 升目をクリックすると selected がその番号になる（-1 は無し）
//   - フォーカス中は矢印キーで選択が動く
//   - hovered にはポインタの下の升目の番号が入る（無ければ -1）
func Heatmap(values []float64, selected, hovered *ui.Signal[int], label string) ui.Element {
	const cell, gap = 14, 3
	weeks := (len(values) + 6) / 7

	// 座標から升目を割り出す。升目の間（gap）は外れにする。
	at := func(x, y float32) int {
		col, row := int(x/(cell+gap)), int(y/(cell+gap))
		if x < 0 || y < 0 || col >= weeks || row >= 7 {
			return -1
		}
		if x-float32(col)*(cell+gap) > cell || y-float32(row)*(cell+gap) > cell {
			return -1
		}
		if i := col*7 + row; i < len(values) {
			return i
		}
		return -1
	}

	box := ui.Box().
		BaseStyle(s.Of(
			s.Width(float32(weeks)*(cell+gap)-gap), s.Height(7*(cell+gap)-gap),
			s.Cursor(s.CursorPointer),
		)).
		Focusable().
		Role(ui.RoleImage).
		Label(label).
		Value(func() string {
			i := selected.Get()
			if i < 0 {
				return ""
			}
			return fmt.Sprintf("week %d, day %d: %.0f%%", i/7+1, i%7+1, values[i]*100)
		})

	choose := func(i int) {
		if i != selected.Peek() {
			selected.Set(i)
			box.SetChanged() // 呼ぶ側の OnChange に伝える
		}
	}

	// OnClick は座標をくれないので、押した位置を覚えておいてクリックで使う。
	pressed := -1
	box.OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerPress && ev.Button == 0 {
			pressed = at(ev.X, ev.Y)
		}
	})
	box.OnClick(func() {
		if pressed >= 0 {
			choose(pressed)
		}
		pressed = -1 // Enter や Space の OnClick では何も選ばない
	})
	box.OnPointerMove(func(x, y float32) { hovered.Set(at(x, y)) })
	box.OnHover(func(in bool) {
		if !in {
			hovered.Set(-1)
		}
	})

	step := map[ui.Key]int{ui.KeyDown: 1, ui.KeyUp: -1, ui.KeyRight: 7, ui.KeyLeft: -7}
	box.OnKey(func(ev ui.KeyEvent) bool {
		d, ok := step[ev.Key]
		if !ok || ev.Mods != 0 {
			return false
		}
		if i := selected.Peek(); i < 0 {
			choose(0)
		} else if n := i + d; n >= 0 && n < len(values) {
			choose(n)
		}
		return true
	})

	// Draw は signal を追跡しない。Peek で読み、変わったら Effect から描き直しを頼む。
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		// s.Palette の色は描くときに決まる目印なので Mix できない。実際の色は p.Theme() にある
		t := p.Theme()
		for i, v := range values {
			cr := ui.Rect{
				X: r.X + float32(i/7)*(cell+gap),
				Y: r.Y + float32(i%7)*(cell+gap),
				W: cell, H: cell,
			}
			p.Fill(cr, t.Surface.Mix(t.Accent, float32(v)), 3)
			switch i {
			case selected.Peek():
				p.Border(cr, t.Text, 2, 3)
			case hovered.Peek():
				p.Border(cr, t.TextMuted, 1, 3)
			}
		}
	})
	ui.Effect(func() {
		selected.Get()
		hovered.Get()
		box.Repaint()
	})
	return box
}
