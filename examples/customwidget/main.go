// customwidget: mygo に無い部品を自前で作って使う例。部品は ./widget にある。
//
//	go run ./examples/customwidget
//	go test ./examples/customwidget/...
package main

import (
	"fmt"
	"log"
	"math"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/podhmo/mygo-sandbox/examples/customwidget/widget"
)

type app struct {
	volume, tone *ui.Signal[float64]
	changes      int // Knob の OnChange が呼ばれた回数

	days              []float64
	selected, hovered *ui.Signal[int]

	tags map[string]*ui.Signal[bool]
}

var tagNames = []string{"go", "ui", "gpu", "a11y"}

func newApp() *app {
	a := &app{
		volume: ui.NewSignal(0.3), tone: ui.NewSignal(0.7),
		selected: ui.NewSignal(-1), hovered: ui.NewSignal(-1),
		tags: map[string]*ui.Signal[bool]{},
	}
	for i := range 7 * 20 {
		a.days = append(a.days, (1+math.Sin(float64(i)*0.37)*math.Cos(float64(i)*0.11))/2)
	}
	for _, name := range tagNames {
		a.tags[name] = ui.NewSignal(false)
	}
	return a
}

var (
	heading = s.FontWeight(s.Bold)
	muted   = s.TextColor(s.Palette.TextMuted)
)

func (a *app) view() {
	ui.Column().Style(s.Size(s.Fill), s.Padding(20), s.Gap(20)).Children(func() {
		ui.Text("Knob").Style(heading)
		ui.Row().Style(s.Gap(24)).Children(func() {
			// 並びが変わらないものは普通の for でよい
			for _, k := range []struct {
				name string
				v    *ui.Signal[float64]
			}{{"Volume", a.volume}, {"Tone", a.tone}} {
				// 下の「Volume 30%」の幅は数字で変わるので、列の幅を固定しないと
				// 左のつまみを回すたびに右の列が左右にずれる。
				ui.Column().Style(s.Width(100), s.Gap(4)).Children(func() {
					widget.Knob(k.v, k.name).OnChange(func() { a.changes++ }).Key(k.name)
					ui.Text(func() string { return fmt.Sprintf("%s %.0f%%", k.name, k.v.Get()*100) }).Style(muted)
				})
			}
		})

		ui.Text("Heatmap").Style(heading)
		widget.Heatmap(a.days, a.selected, a.hovered, "Activity").Key("activity")
		ui.Text(func() string {
			if i := a.hovered.Get(); i >= 0 {
				return fmt.Sprintf("hover: week %d day %d = %.2f", i/7+1, i%7+1, a.days[i])
			}
			if i := a.selected.Get(); i >= 0 {
				return fmt.Sprintf("selected: week %d day %d = %.2f", i/7+1, i%7+1, a.days[i])
			}
			return "hover or click a cell"
		}).Style(muted)

		ui.Text("Chip (ToggleBase)").Style(heading)
		ui.Row().Style(s.Gap(8)).Children(func() {
			for _, name := range tagNames {
				widget.Chip(a.tags[name], name).Key(name)
			}
		})
	})
}

func main() {
	a := newApp()
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
			Title:   "Custom widgets",
			Width:   420,
			Height:  460,
			Content: ui.View(a.view),
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
