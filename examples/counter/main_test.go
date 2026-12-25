package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/podhmo/mygo-sandbox/internal/uitest"
)

func TestCounter(t *testing.T) {
	tt := ui.NewTester(view, 320, 220)
	uitest.Check(t, tt)
	for _, label := range []string{"+1", "+1", "+1", "-1"} {
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	// HasText は部分一致なので、ボタンの "+1" などに当たらないよう完全一致で見る
	if !tt.HasExactText("2") {
		t.Errorf("texts=%q", tt.Texts())
	}
}
