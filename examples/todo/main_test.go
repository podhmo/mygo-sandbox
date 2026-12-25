package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/podhmo/mygo-sandbox/internal/uitest"
)

func TestTodo(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.view, 420, 480)
	uitest.Check(t, tt)

	// AutoFocus された入力にタイプして Enter
	tt.Type("buy milk")
	tt.Key(0, ui.KeyEnter)
	// ボタンからも追加
	tt.Type("write docs")
	if err := tt.Click("Add"); err != nil {
		t.Fatal(err)
	}
	if len(a.items.Peek()) != 2 {
		t.Fatalf("items=%v texts=%q", a.items.Peek(), tt.Texts())
	}
	if !tt.HasExactText("2 / 2 remaining") {
		t.Errorf("texts=%q", tt.Texts())
	}

	if err := tt.Click("buy milk"); err != nil {
		t.Fatal(err)
	}
	if !a.items.Peek()[0].done.Peek() || !tt.HasExactText("1 / 2 remaining") {
		t.Errorf("items=%v texts=%q", a.items.Peek(), tt.Texts())
	}

	if err := tt.Click("Delete write docs"); err != nil {
		t.Fatal(err)
	}
	if len(a.items.Peek()) != 1 || !tt.HasExactText("0 / 1 remaining") {
		t.Errorf("items=%v texts=%q", a.items.Peek(), tt.Texts())
	}

	// SNAPSHOT=path を渡すとウィンドウ無しで描画したフレームを PNG で保存する
	uitest.Snapshot(t, tt)
}
