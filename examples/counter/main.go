// counter: mygo の native UI の最小例。
//
//	go run ./examples/counter
package main

import (
	"log"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// view はウィンドウを開くときに 1 回だけ動き、要素を作る。
// 変わる値は signal に入れ、signal を渡した所だけが後から更新される。
func view() {
	n := ui.NewSignal(0)
	add := func(d int) func() {
		return func() { n.Update(func(v int) int { return v + d }) }
	}

	ui.Column().Style(s.Size(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(12)).Children(func() {
		// n.Get() の結果ではなく n そのものを渡す。値を渡すと最初の表示のまま変わらない。
		ui.Textf("%d", n).Style(s.FontSize(48), s.FontWeight(s.Bold))
		ui.Row().Style(s.Gap(8)).Children(func() {
			// Key は実ウィンドウの E2E (e2e_test.go) で要素を探すための名前
			ui.Button("-1").OnClick(add(-1)).Key("dec")
			ui.PrimaryButton("+1").OnClick(add(1)).Key("inc")
		})
	})
}

func main() {
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
			Title:   "Counter",
			Width:   320,
			Height:  220,
			Content: ui.View(view),
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
