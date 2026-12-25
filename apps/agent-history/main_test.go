package main

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/podhmo/mygo-sandbox/apps/agent-history/internal/history"
	"github.com/podhmo/mygo-sandbox/apps/agent-history/internal/redact"
	"github.com/podhmo/mygo-sandbox/internal/uitest"
)

// fakeSource はメモリ上の history.Source。UI のテスト用。
type fakeSource struct {
	id, name, assistant string
	sessions            []*history.Session
	entries             map[string][]history.Entry
}

func (f *fakeSource) ID() string                            { return f.id }
func (f *fakeSource) Name() string                          { return f.name }
func (f *fakeSource) AssistantName() string                 { return f.assistant }
func (f *fakeSource) Sessions() ([]*history.Session, error) { return f.sessions, nil }
func (f *fakeSource) Entries(s *history.Session) ([]history.Entry, error) {
	return f.entries[s.ID], nil
}
func (f *fakeSource) ResumeCommand(s *history.Session) string { return f.id + " resume " + s.ID }

func at(h int) time.Time { return time.Date(2026, 11, 1, h, 0, 0, 0, time.UTC) }

func fixtures() []history.Source {
	alpha := &fakeSource{id: "alpha", name: "Alpha Agent", assistant: "Alpha"}
	alpha.sessions = []*history.Session{
		{Source: alpha, ID: "a1", Title: "hello world を書く", FirstPrompt: "Go で hello world", Cwd: "/tmp/demo", Start: at(1), End: at(2), Prompts: 2},
	}
	alpha.entries = map[string][]history.Entry{"a1": {
		{Kind: history.KindUser, Time: at(1), Text: "Go で hello world"},
		{Kind: history.KindThinking, Time: at(1), Text: "考え中"},
		{Kind: history.KindAssistant, Time: at(1), Text: "**main.go** を作ります。"},
		{Kind: history.KindTool, Time: at(1), Tool: "Bash", Text: "go run .", Result: "hello world"},
		{Kind: history.KindUser, Time: at(2), Text: "ついでにテストも", Queued: true},
		{Kind: history.KindAssistant, Time: at(2), Text: "完了しました。"},
	}}
	beta := &fakeSource{id: "beta", name: "Beta Agent", assistant: "Beta"}
	beta.sessions = []*history.Session{
		{Source: beta, ID: "b1", Title: "readme-fix", FirstPrompt: "README を直して", Cwd: "/tmp/demo", Start: at(3), End: at(4), Prompts: 1},
		{Source: beta, ID: "b2", Title: "alice の設定を確認", FirstPrompt: "設定", Cwd: "/Users/alice/work", Start: at(5), End: at(6), Prompts: 1},
	}
	beta.entries = map[string][]history.Entry{"b1": {
		{Kind: history.KindUser, Time: at(3), Text: "README を直して"},
		{Kind: history.KindAssistant, Time: at(4), Text: "直しました。"},
	}, "b2": {
		{Kind: history.KindUser, Time: at(5), Text: "連絡先は bob@corp.co.jp です"},
		{Kind: history.KindTool, Time: at(5), Tool: "Bash", Text: "cat /Users/alice/.env", Result: "API_KEY=abcd1234efgh"},
	}}
	return []history.Source{alpha, beta}
}

// newTester は一覧を読み終えたところまで進めた画面を返す。読み込みは本物と同じく
// goroutine で動くので、待つところは uitest.WaitText で結果が出るまでフレームを進める。
func newTester(t *testing.T) *ui.Tester {
	t.Helper()
	return newTesterWith(t, fixtures(), "3 sessions")
}

func newTesterWith(t *testing.T, sources []history.Source, until string) *ui.Tester {
	t.Helper()
	a := newApp(sources)
	a.redactor = redact.New(redact.Options{Home: "/Users/alice", Users: []string{"alice"}})
	tt := ui.NewTester(a.view, 1000, 700)
	uitest.Check(t, tt)
	uitest.WaitText(t, tt, until)
	return tt
}

func click(t *testing.T, tt *ui.Tester, text string) {
	t.Helper()
	if err := tt.Click(text); err != nil {
		t.Fatalf("%v: texts=%q", err, tt.Texts())
	}
}

func TestViewer(t *testing.T) {
	tt := newTester(t)

	// 取得元が違っても同じ作業ディレクトリなら 1 つのプロジェクトにまとまる
	if !tt.HasExactText("3 sessions in 2 projects") {
		t.Fatalf("grouping: texts=%q", tt.Texts())
	}
	if !tt.HasText("Choose a session") || !tt.HasText("hello world を書く") || !tt.HasText("readme-fix") || !tt.HasText("3 sessions") {
		t.Fatalf("texts=%q", tt.Texts())
	}

	click(t, tt, "hello world を書く")
	uitest.WaitText(t, tt, "Tools  1") // 件数は会話を読み終えると出る
	for _, s := range []string{"Go で hello world", "完了しました。", "ついでにテストも"} {
		if !tt.HasText(s) {
			t.Errorf("missing %q: texts=%q", s, tt.Texts())
		}
	}
	if !tt.HasExactText("Alpha") {
		t.Errorf("assistant label comes from the source: %q", tt.Texts())
	}
	if tt.HasText("考え中") || hasPrefix(tt.Texts(), "⚙ Bash") != "" {
		t.Errorf("thinking and tools are hidden by default: %q", tt.Texts())
	}

	// ツールを表示すると折りたたまれた行が出て、開くと結果が見える
	click(t, tt, "Tools")
	toolTitle := hasPrefix(tt.Texts(), "⚙ Bash")
	if toolTitle == "" {
		t.Fatalf("no tool row: %q", tt.Texts())
	}
	click(t, tt, toolTitle)
	tt.Advance(time.Second)
	if !tt.HasExactText("hello world") {
		t.Errorf("tool result not shown: %q", tt.Texts())
	}

	click(t, tt, "Copy resume command")
	if got := tt.Clipboard(); got != "alpha resume a1" {
		t.Errorf("copied=%q", got)
	}
	if !tt.HasText("Copied: alpha resume a1") {
		t.Errorf("no toast: %q", tt.Texts())
	}

	// Tools / Thinking の切り替えには件数が出る
	if !tt.HasText("Tools  1") || !tt.HasText("Thinking  1") {
		t.Errorf("toggle counts: %q", tt.Texts())
	}

	// 取得元で絞り込み (ドロップダウン)
	chooseAgent := func(name string) {
		t.Helper()
		click(t, tt, "Agent")
		click(t, tt, name)
		tt.Frame()
	}
	chooseAgent("Beta Agent")
	if !tt.HasExactText("2 sessions") {
		t.Errorf("agent filter: texts=%q", tt.Texts())
	}
	chooseAgent("All agents")
	if !tt.HasExactText("3 sessions") {
		t.Errorf("all agents: texts=%q", tt.Texts())
	}

	// 検索で絞り込み
	click(t, tt, "Search sessions")
	tt.Type("readme")
	if !tt.HasExactText("1 session") || !tt.HasExactText("readme-fix") {
		t.Errorf("search: texts=%q", tt.Texts())
	}
	// 選んだ行が絞り込みで消えても、会話は表示したまま
	if !tt.HasText("完了しました。") {
		t.Errorf("conversation went with its row: %q", tt.Texts())
	}

	uitest.Snapshot(t, tt)

	// 絞り込みを戻すと、選択も元の行に戻る
	for range "readme" {
		tt.Key(0, ui.KeyBackspace)
	}
	if row, ok := tt.AccessNamed("hello world を書く"); !ok || !row.Selected {
		t.Errorf("selection did not come back: %+v", row)
	}
}

func hasPrefix(texts []string, prefix string) string {
	for _, s := range texts {
		if strings.HasPrefix(s, prefix) {
			return s
		}
	}
	return ""
}

func TestMasking(t *testing.T) {
	tt := newTester(t)

	// 既定でオン: サイドバーのパスとタイトルも伏せる
	// プロジェクトの見出しはディレクトリ名と親のパスに分けて出す
	if !tt.HasText("work") || !tt.HasText("~") || !tt.HasText("‹user› の設定を確認") || tt.HasText("alice の設定を確認") {
		t.Fatalf("sidebar not masked: %q", tt.Texts())
	}
	for _, s := range tt.Texts() {
		if strings.Contains(s, "alice") {
			t.Errorf("unmasked text in the sidebar: %q", s)
		}
	}
	click(t, tt, "‹user› の設定を確認")
	uitest.WaitText(t, tt, "Tools  1")
	click(t, tt, "Tools")
	if !tt.HasText("連絡先は ‹email› です") {
		t.Errorf("email not masked: %q", tt.Texts())
	}
	tool := hasPrefix(tt.Texts(), "⚙ Bash")
	if tool != "⚙ Bash  cat ~/.env" {
		t.Errorf("tool title: %q", tool)
	}
	click(t, tt, tool)
	tt.Advance(time.Second)
	if !tt.HasText("API_KEY=‹redacted:value›") || tt.HasText("API_KEY=abcd1234efgh") {
		t.Errorf("tool result not masked: %q", tt.Texts())
	}

	// コピーするコマンドは本物、表示は伏せる
	click(t, tt, "Copy resume command")
	if got := tt.Clipboard(); got != "beta resume b2" {
		t.Errorf("copied=%q", got)
	}

	// オフにすると元の文字列 (会話も読み直す)
	click(t, tt, "Mask private information")
	uitest.WaitText(t, tt, "連絡先は bob@corp.co.jp です")
	if !tt.HasText("alice の設定を確認") {
		t.Errorf("unmasked: %q", tt.Texts())
	}

	// 検索は元の文字列に対して効く
	click(t, tt, "Mask private information")
	click(t, tt, "Search sessions")
	tt.Type("alice")
	if !tt.HasExactText("1 session") || !tt.HasText("‹user› の設定を確認") {
		t.Errorf("search on raw text: texts=%q", tt.Texts())
	}
}

func TestCopyMarkdown(t *testing.T) {
	tt := newTester(t)
	click(t, tt, "‹user› の設定を確認")
	uitest.WaitText(t, tt, "Tools  1")
	for _, c := range []struct {
		item     string
		has, not []string
	}{
		{"Prompts only", []string{"## 1. You", "連絡先は ‹email› です"}, []string{"Beta ·", "bob@corp.co.jp"}},
		{"Prompts and replies", []string{"## You", "連絡先は ‹email› です"}, []string{"API_KEY"}},
	} {
		click(t, tt, "Copy as Markdown")
		if err := tt.ChooseMenuItem(c.item); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		got := tt.Clipboard()
		if !strings.HasPrefix(got, "# ‹user› の設定を確認\n") || !strings.Contains(got, "- Project: `~/work`") {
			t.Errorf("%s: header: %q", c.item, got)
		}
		for _, h := range c.has {
			if !strings.Contains(got, h) {
				t.Errorf("%s: missing %q in %q", c.item, h, got)
			}
		}
		for _, n := range c.not {
			if strings.Contains(got, n) {
				t.Errorf("%s: unexpected %q in %q", c.item, n, got)
			}
		}
	}
	if !tt.HasText("Copied Markdown (prompts and replies, masked") {
		t.Errorf("no toast: %q", tt.Texts())
	}

	// マスクを切ると元の内容
	click(t, tt, "Mask private information")
	uitest.WaitText(t, tt, "連絡先は bob@corp.co.jp です")
	click(t, tt, "Copy as Markdown")
	if err := tt.ChooseMenuItem("Prompts only"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := tt.Clipboard(); !strings.Contains(got, "bob@corp.co.jp") || !strings.Contains(got, "/Users/alice/work") {
		t.Errorf("unmasked: %q", got)
	}
}

// gatedSource は、テストが gate に送るまで会話を返さない取得元。読み込み中の表示を試すため。
type gatedSource struct {
	*fakeSource
	gate chan struct{}
	err  error
}

func (g *gatedSource) Entries(s *history.Session) ([]history.Entry, error) {
	<-g.gate
	es, _ := g.fakeSource.Entries(s)
	return es, g.err
}

func gated() *gatedSource {
	g := &gatedSource{gate: make(chan struct{}), fakeSource: &fakeSource{id: "gated", name: "Gated", assistant: "Gated", entries: map[string][]history.Entry{}}}
	for _, id := range []string{"one", "two"} {
		g.sessions = append(g.sessions, &history.Session{Source: g, ID: id, Title: "session " + id, Cwd: "/tmp/demo", Start: at(1), End: at(2), Prompts: 1})
		for i := range 60 {
			g.entries[id] = append(g.entries[id], history.Entry{Kind: history.KindUser, Time: at(1), Text: fmt.Sprintf("%s-%02d bob@corp.co.jp", id, i)})
		}
	}
	return g
}

func isLoading(tt *ui.Tester) bool {
	_, ok := tt.Find("Loading conversation")
	return ok
}

// マスクを切り替えて読み直す間は前の内容を見せず、読み終えたら同じ位置に戻る。
func TestMaskToggleKeepsPosition(t *testing.T) {
	g := gated()
	tt := newTesterWith(t, []history.Source{g}, "2 sessions")
	click(t, tt, "session one")
	if !isLoading(tt) {
		t.Fatalf("no spinner: %q", tt.Texts())
	}
	g.gate <- struct{}{}
	uitest.WaitText(t, tt, "one-00 ‹email›")

	tt.Scroll(ui.Point{X: 700, Y: 400}, 0, 1500)
	tt.Advance(time.Second)
	first := hasPrefix(tt.Texts(), "one-")
	if first == "" || first == "one-00 ‹email›" {
		t.Fatalf("did not scroll: %q", tt.Texts())
	}

	click(t, tt, "Mask private information") // オフ
	g.gate <- struct{}{}
	uitest.WaitText(t, tt, strings.Replace(first, "‹email›", "bob@corp.co.jp", 1))

	click(t, tt, "Mask private information") // オン
	if s := hasPrefix(tt.Texts(), "one-"); s != "" || !isLoading(tt) {
		t.Errorf("shows %q while masking again", s)
	}
	g.gate <- struct{}{}
	uitest.WaitText(t, tt, first)
	if got := hasPrefix(tt.Texts(), "one-"); got != first {
		t.Errorf("moved from %q to %q", first, got)
	}
}

// 読み込み中に別のセッションを選んだら、先に選んだ方の結果は捨てる。
func TestSwitchWhileLoading(t *testing.T) {
	g := gated()
	tt := newTesterWith(t, []history.Source{g}, "2 sessions")
	click(t, tt, "session one")
	click(t, tt, "session two")
	g.gate <- struct{}{}
	g.gate <- struct{}{}
	uitest.WaitText(t, tt, "two-00 ‹email›")
	if s := hasPrefix(tt.Texts(), "one-"); s != "" {
		t.Errorf("shows %q of the other session", s)
	}
}

func TestLoadError(t *testing.T) {
	g := gated()
	g.err = errors.New("cannot read /Users/alice/log")
	tt := newTesterWith(t, []history.Source{g}, "2 sessions")
	click(t, tt, "session one")
	g.gate <- struct{}{}
	uitest.WaitText(t, tt, "cannot read ~/log")
	if isLoading(tt) || hasPrefix(tt.Texts(), "one-") != "" {
		t.Errorf("texts=%q", tt.Texts())
	}
}
