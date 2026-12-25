package widget

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var chipStyle = s.Of(
	s.Padding(4, 12), s.Radius(999),
	s.BorderWidth(1), s.BorderColor(s.Palette.Border),
	s.Hover(s.Background(s.Palette.SurfaceHover)),
	s.Checked(
		s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText),
		s.BorderColor(s.Palette.Accent),
	),
)

// Chip はオン・オフを切り替える丸いタグ。見た目の無い ToggleBase に
// 見た目だけを付けたもの。クリック、Space、フォーカス、支援技術への
// 伝え方（toggle button、押されているか）は ToggleBase がやる。
//
// 状態ごとの見た目は if で分けず、s.Hover や s.Checked に書いておくと
// 部品が切り替えてくれる。BaseStyle にしたので、呼ぶ側の Style で上書きできる。
//
// 既存の部品の「見た目だけ違うもの」が欲しいときは、Draw から書くより
// この *Base を使う方が短く、キーボードやアクセシビリティも揃う。
func Chip(on *ui.Signal[bool], text string) ui.Element {
	return ui.ToggleBase(on).BaseStyle(chipStyle).Children(func() { ui.Text(text) })
}
