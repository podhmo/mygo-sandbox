package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/podhmo/mygo-sandbox/internal/uitest"
)

func TestAsync(t *testing.T) {
	reply := make(chan string)
	a := &app{fetch: func() string { return <-reply }}
	tt := ui.NewTester(a.view, 320, 240)
	uitest.Check(t, tt)

	if err := tt.Click("Fetch"); err != nil {
		t.Fatal(err)
	}
	if _, ok := tt.Find("Loading"); !ok {
		t.Fatalf("not loading: texts=%q", tt.Texts())
	}

	// goroutine は本物のまま動かし、c.Post で届いた分を Frame で反映する
	reply <- "ok"
	uitest.WaitText(t, tt, "ok")
	if _, ok := tt.Find("Loading"); ok {
		t.Errorf("still loading: texts=%q", tt.Texts())
	}
}

func TestClock(t *testing.T) {
	tt := ui.NewTester((&app{}).view, 320, 240)
	uitest.Check(t, tt)
	before := tt.Texts()[0]
	for range 2 { // 予約が 1 回で終わらず続くこと
		tt.Advance(time.Second)
		after := tt.Texts()[0]
		if after == before {
			t.Fatalf("clock stopped at %s", after)
		}
		before = after
	}
}
