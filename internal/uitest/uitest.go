// Package uitest は mygo の UI テストで共通に使う小道具。
package uitest

import (
	"image/png"
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Check は、テストの終わりに signal の使い間違いが無かったことを確かめる。
// どれもコンパイルは通り、「表示が更新されない」という形でしか現れない。
func Check(t *testing.T, tt *ui.Tester) {
	t.Helper()
	t.Cleanup(func() {
		t.Helper()
		for _, c := range []struct {
			what  string
			where []string
		}{
			{"signals read once in a view body", tt.Untracked()},
			{"signals written while a view or binding runs", tt.OwnedWrites()},
			{"watches and effects that follow no signal", tt.StaticEffects()},
			{"memos used after their component went", tt.DisposedMemos()},
		} {
			if len(c.where) > 0 {
				t.Errorf("%s: %q", c.what, c.where)
			}
		}
	})
}

// Snapshot は環境変数 SNAPSHOT にパスがあれば、最後のフレームを PNG で保存する。
func Snapshot(t *testing.T, tt *ui.Tester) {
	t.Helper()
	path := os.Getenv("SNAPSHOT")
	if path == "" {
		return
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}

// WaitText は text が表示されるまでフレームを進める。goroutine が Context.Post で
// 渡した結果は Frame で反映されるので、読み込みを同期の実装に差し替えなくてよい。
func WaitText(t *testing.T, tt *ui.Tester, text string) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); !tt.HasExactText(text); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("%q did not show: texts=%q", text, tt.Texts())
		}
		tt.Frame()
	}
}
