// async: 別 goroutine の処理結果を Context.Post で UI に反映する例。
//
//	go run ./examples/async
package main

import (
	"log"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type app struct {
	// fetch は重い処理の代わり。別 goroutine で呼ぶ。
	fetch func() string
}

func (a *app) view() {
	// ui.Current() は view の中 (メインスレッド) で取り、goroutine にはこの c を渡す
	c := ui.Current()

	// 時計: c.After(d, fn) は d 後に fn を 1 回だけ呼ぶので、次の予約も自分でする
	now := ui.NewSignal(c.Now())
	var tick func()
	tick = func() {
		now.Set(c.Now())
		c.After(time.Second, tick)
	}
	c.After(time.Second, tick)

	loading := ui.NewSignal(false)
	result := ui.NewSignal("")
	// 「開始 → 読み込み中 → 結果」を素直に書いた形。引数が変わるたびに取り直す、
	// 途中で取り消す、失敗を表示する、まで要るなら ui.NewAsync がある。
	start := func() {
		loading.Set(true)
		result.Set("")
		go func() {
			got := a.fetch()
			// signal はメインスレッドのもの。別 goroutine からは必ず Post 経由で変える
			c.Post(func() {
				loading.Set(false)
				result.Set(got)
			})
		}()
	}

	ui.Column().Style(s.Size(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(12)).Children(func() {
		ui.Text(func() string { return now.Get().Format("15:04:05") }).Style(s.FontSize(28), s.FontWeight(s.Bold))
		ui.PrimaryButton("Fetch").Disabled(loading).OnClick(start)
		// view は 1 回しか動かないので、出し分けは if ではなく ui.Show
		ui.Show(loading, func() {
			ui.Spinner().Label("Loading")
		}, func() {
			ui.Show(func() bool { return result.Get() != "" }, func() { ui.Text(result) })
		})
	})
}

func main() {
	a := &app{fetch: func() string {
		time.Sleep(1500 * time.Millisecond) // 重い処理のつもり
		return "fetched at " + time.Now().Format("15:04:05")
	}}
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
			Title:   "Async",
			Width:   320,
			Height:  240,
			Content: ui.View(a.view),
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
