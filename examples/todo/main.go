// todo: テキスト入力・チェックボックス・スクロール・リスト描画の例。
//
//	go run ./examples/todo
package main

import (
	"log"
	"slices"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// item のうち後から変わる done だけを signal にする。
// こうすると、チェックしても行は作り直されず、done を読む所だけが更新される。
type item struct {
	id    int
	title string
	done  *ui.Signal[bool]
}

type app struct {
	input  *ui.Signal[string]
	items  *ui.Signal[[]*item]
	nextID int
}

func newApp() *app {
	return &app{
		input: ui.NewSignal(""),
		// スライスは == で比べられないので NewSignalFunc。nil は「Set のたびに知らせる」
		items: ui.NewSignalFunc([]*item(nil), nil),
	}
}

func (a *app) add() {
	title := strings.TrimSpace(a.input.Peek())
	if title == "" {
		return
	}
	a.nextID++
	it := &item{id: a.nextID, title: title, done: ui.NewSignal(false)}
	a.items.Update(func(items []*item) []*item { return append(items, it) })
	a.input.Set("")
}

func (a *app) remove(it *item) {
	a.items.Update(func(items []*item) []*item {
		return slices.DeleteFunc(slices.Clone(items), func(x *item) bool { return x == it })
	})
}

func (a *app) view() {
	total := ui.NewMemo(func() int { return len(a.items.Get()) })
	remaining := ui.NewMemo(func() int {
		n := 0
		for _, it := range a.items.Get() {
			if !it.done.Get() {
				n++
			}
		}
		return n
	})

	ui.Column().Style(s.Size(s.Fill), s.Padding(16), s.Gap(12)).Children(func() {
		ui.Text("Todo").Style(s.FontSize(22), s.FontWeight(s.Bold))

		ui.Row().Style(s.Gap(8)).Children(func() {
			// Enter (OnSubmit) でもボタンでも追加できる。
			// Placeholder や OnSubmit は入力欄だけのメソッドなので、Style などより先に呼ぶ
			ui.TextInput(a.input).Placeholder("What needs to be done?").OnSubmit(a.add).AutoFocus().Style(s.Grow(1))
			ui.PrimaryButton("Add").OnClick(a.add).
				Disabled(func() bool { return strings.TrimSpace(a.input.Get()) == "" })
		})

		ui.ScrollView().Style(s.Grow(1)).Children(func() {
			ui.Column().Style(s.Gap(6)).Children(func() {
				// view は 1 回しか動かないので、増減する行は for ではなく ui.For で並べる
				ui.For(a.items, func(it *item) int { return it.id }, func(it *item) {
					ui.Row().Style(s.Gap(8)).Children(func() {
						ui.Checkbox(it.done, it.title).Style(s.Grow(1))
						ui.Button("Delete").Label("Delete " + it.title).OnClick(func() { a.remove(it) })
					})
				})
			})
		})

		ui.Textf("%d / %d remaining", remaining, total).Style(s.TextColor(s.Palette.TextMuted))
	})
}

func main() {
	a := newApp()
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
			Title:   "Todo",
			Width:   420,
			Height:  480,
			Content: ui.View(a.view),
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
