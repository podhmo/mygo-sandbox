// agent-history: コーディングエージェント (Claude Code, Codex, ...) の過去のセッションを
// 一覧して読むビューア。
//
//	go run ./apps/agent-history
//	go run ./apps/agent-history -claude-root DIR
//	go tool mygo dev apps/agent-history    # live reload で開発
//
// 取得元は internal/history.Source を実装したパッケージ。新しいエージェントに
// 対応するときは internal/<agent> を作り、sources() に足す。
package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"github.com/podhmo/mygo-sandbox/apps/agent-history/internal/agy"
	"github.com/podhmo/mygo-sandbox/apps/agent-history/internal/claudecode"
	"github.com/podhmo/mygo-sandbox/apps/agent-history/internal/codex"
	"github.com/podhmo/mygo-sandbox/apps/agent-history/internal/devin"
	"github.com/podhmo/mygo-sandbox/apps/agent-history/internal/history"
	"github.com/podhmo/mygo-sandbox/apps/agent-history/internal/opencode"
	"github.com/podhmo/mygo-sandbox/apps/agent-history/internal/redact"
)

// allAgents は取得元の絞り込みで「すべて」を表す選択肢。
const allAgents = "All agents"

// row はサイドバーのリストの 1 行。プロジェクトの見出しかセッション。
type row struct {
	project *history.Project
	session *history.Session
}

func (r row) key() string {
	if r.project != nil {
		return "p:" + r.project.Path
	}
	return "s:" + r.session.Source.ID() + ":" + r.session.ID
}

// item は会話の 1 項目と、その折りたたみの開閉。
type item struct {
	history.Entry
	index int
	open  *ui.Signal[bool]
}

// conversation は読み込んだ会話。
type conversation struct {
	session *history.Session // 読み込み前は nil
	items   []*item
	counts  map[history.EntryKind]int // 種類ごとの件数 (Tools / Thinking の切り替えに出す)
	err     error
}

// app の状態。変わる値は signal に入れ、メインスレッドでだけ読み書きする。
type app struct {
	sources  []history.Source
	redactor *redact.Redactor
	md       markdown.Options

	// 一覧
	projects *ui.Signal[[]*history.Project]
	loading  *ui.Signal[bool]
	loadErr  *ui.Signal[error]
	query    *ui.Signal[string]
	agent    *ui.Signal[string] // 絞り込む取得元の名前。allAgents ならすべて
	rows     *ui.Memo[[]row]    // 絞り込んだ結果
	selected *ui.Signal[string] // 選ばれている行の key
	sidebarW *ui.Signal[float32]

	// 会話
	current      *ui.Signal[*history.Session]
	convo        *ui.Signal[conversation]
	convoLoading *ui.Signal[bool]
	showTools    *ui.Signal[bool]
	showThinking *ui.Signal[bool]

	// マスキング (docs/sketch/ja/agent-history-masking.md)
	mask      *ui.Signal[bool]
	maskCache map[string]string
}

func newApp(sources []history.Source) *app {
	a := &app{
		sources:  sources,
		redactor: redact.New(redact.Options{}),

		projects: ui.NewSignalFunc([]*history.Project(nil), nil),
		loading:  ui.NewSignal(true), // view が loadProjects を呼ぶ
		loadErr:  ui.NewSignalFunc(error(nil), nil),
		query:    ui.NewSignal(""),
		agent:    ui.NewSignal(allAgents),
		selected: ui.NewSignal(""),
		sidebarW: ui.NewSignal[float32](340),

		current:      ui.NewSignal[*history.Session](nil),
		convo:        ui.NewSignalFunc(conversation{}, nil),
		convoLoading: ui.NewSignal(false),
		showTools:    ui.NewSignal(false),
		showThinking: ui.NewSignal(false),

		mask:      ui.NewSignal(true),
		maskCache: map[string]string{},
	}
	a.rows = ui.NewMemoFunc(a.filter, slices.Equal)
	return a
}

// --- 状態の更新 ---

// loadProjects は全セッションを別 goroutine で集計する。
func (a *app) loadProjects(c *ui.Context) {
	go func() {
		start := time.Now()
		ps, err := history.Load(a.sources)
		log.Printf("loaded %d projects in %s", len(ps), time.Since(start))
		c.Post(func() {
			a.loading.Set(false)
			a.projects.Set(ps)
			a.loadErr.Set(err)
		})
	}()
}

// filter は検索と取得元で絞り込んだ行を返す。検索はマスク前の文字列に対して行う。
func (a *app) filter() []row {
	q := strings.ToLower(strings.TrimSpace(a.query.Get()))
	agent := a.agent.Get()
	var rows []row
	for _, p := range a.projects.Get() {
		head := len(rows)
		for _, ses := range p.Sessions {
			if agent != allAgents && ses.Source.Name() != agent {
				continue
			}
			if q != "" && !strings.Contains(strings.ToLower(ses.Title+"\n"+ses.FirstPrompt+"\n"+p.Path), q) {
				continue
			}
			if len(rows) == head {
				rows = append(rows, row{project: p})
			}
			rows = append(rows, row{session: ses})
		}
	}
	return rows
}

// countRows は一覧に出ているプロジェクトとセッションの数を返す。
func (a *app) countRows() (projects, sessions int) {
	for _, r := range a.rows.Get() {
		if r.project != nil {
			projects++
		} else {
			sessions++
		}
	}
	return projects, sessions
}

// choose は key の行のセッションを表示する。絞り込みで行が消えても表示は変えない。
func (a *app) choose(key string) {
	for _, r := range a.rows.Peek() {
		if r.session != nil && r.key() == key {
			a.current.Set(r.session)
			return
		}
	}
}

// loadConvo は会話を別 goroutine で読む。mask なら伏せる (本文は量が多いのでこれも goroutine で)。
func (a *app) loadConvo(c *ui.Context, ses *history.Session, mask bool) {
	a.convoLoading.Set(true)
	go func() {
		es, err := ses.Source.Entries(ses)
		if mask {
			es = a.redactor.Entries(es)
		}
		c.Post(func() {
			if ses != a.current.Peek() || mask != a.mask.Peek() {
				return // 読み込み中に別のセッションが選ばれた、またはマスクが切り替えられた
			}
			cv := conversation{session: ses, counts: map[history.EntryKind]int{}, err: err}
			for i, e := range es {
				cv.counts[e.Kind]++
				cv.items = append(cv.items, &item{Entry: e, index: i, open: ui.NewSignal(false)})
			}
			a.convo.Set(cv)
			a.convoLoading.Set(false)
		})
	}()
}

// shown は会話のうち、Tools / Thinking の切り替えに従って表示するもの。
func (a *app) shown() []*item {
	var items []*item
	for _, it := range a.convo.Get().items {
		if it.Kind == history.KindTool && !a.showTools.Get() || it.Kind == history.KindThinking && !a.showThinking.Get() {
			continue
		}
		items = append(items, it)
	}
	return items
}

var markdownChoices = []struct {
	label string
	level history.MarkdownLevel
}{
	{"Prompts only", history.PromptsOnly},
	{"Prompts and replies", history.PromptsAndReplies},
	{"Prompts, replies and thinking", history.PromptsRepliesThink},
}

// copyMarkdown は会話をマークダウンにしてコピーする。マスクがオンなら伏せた内容をコピーする
// (会話はマスク済みで読み込まれている)。表示の Tools / Thinking の切り替えには左右されない。
func (a *app) copyMarkdown(c *ui.Context, ses *history.Session, level history.MarkdownLevel, label string) {
	var entries []history.Entry
	for _, it := range a.convo.Peek().items {
		entries = append(entries, it.Entry)
	}
	md := history.Markdown(history.MarkdownMeta{
		Title:         a.v(ses.Title),
		Agent:         ses.Source.Name(),
		AssistantName: ses.Source.AssistantName(),
		Project:       a.v(shortPath(ses.Cwd)),
		Branch:        a.v(ses.GitBranch),
		Start:         ses.Start,
		End:           ses.End,
		SessionID:     ses.ID,
	}, entries, level)
	c.WriteClipboard(md)
	masked := ""
	if a.mask.Peek() {
		masked = ", masked"
	}
	c.Toast(fmt.Sprintf("Copied Markdown (%s%s, %d lines)", strings.ToLower(label), masked, strings.Count(md, "\n")))
}

// v は表示する文字列を、マスクがオンなら伏せて返す。サイドバーやヘッダーの短い文字列用。
// mask を読むので、表示に使うときは masked のように関数で包んで渡す。
func (a *app) v(text string) string {
	if !a.mask.Get() || text == "" {
		return text
	}
	if m, ok := a.maskCache[text]; ok {
		return m
	}
	m := a.redactor.String(text)
	a.maskCache[text] = m
	return m
}

// masked は、マスクの切り替えに追従する文字列。
func (a *app) masked(text string) func() string {
	return func() string { return a.v(text) }
}

// --- view ---
// どの関数も要素を作るときに 1 回だけ動く。後から変わるものは signal か、signal を読む関数で渡す。

// convoWidth は会話の本文の最大幅。広い窓でも 1 行が長くなりすぎないようにする。
const convoWidth = 860

var (
	fill   = s.Size(s.Fill)
	center = s.Of(s.Align(s.Center), s.Justify(s.Center))
	bold   = s.FontWeight(s.Bold)
	muted  = s.TextColor(s.Palette.TextMuted)
	danger = s.TextColor(s.Palette.Danger)
	small  = s.FontSize(12)
	tiny   = s.FontSize(11)
	oneRow = s.Of(s.NoWrap(true), s.Ellipsis("…")) // 1 行に収め、あふれたら省略する
	inline = s.Of(s.Gap(6), s.Align(s.Center))
)

func (a *app) view() {
	c := ui.Current()
	a.loadProjects(c)
	// クリックでもキーボードでも、行が選ばれたらそのセッションを表示する
	ui.Watch(a.selected.Get, func(key, _ string) { a.choose(key) })
	type request struct {
		session *history.Session
		mask    bool
	}
	ui.Watch(func() request { return request{a.current.Get(), a.mask.Get()} }, func(r, _ request) {
		if r.session != nil {
			a.loadConvo(c, r.session, r.mask)
		}
	})

	ui.Split(a.sidebarW, a.sidebar, func() {
		ui.DynamicOn(a.current.Get, func(ses *history.Session) {
			if ses == nil {
				a.emptyState()
			} else {
				a.conversation(ses)
			}
		})
	}).Style(fill)
}

// agentColor は取得元ごとの目印の色。sources の並び順で決める。
func (a *app) agentColor(src history.Source) s.Color {
	hues := []float32{265, 150, 35, 200, 330, 90}
	for i, x := range a.sources {
		if x == src {
			return s.Oklch(0.62, 0.15, hues[i%len(hues)])
		}
	}
	return s.Oklch(0.62, 0, 0)
}

// agentDot は取得元の色の小さな丸。
func (a *app) agentDot(src history.Source) ui.Element {
	return ui.Box().Style(s.Size(8), s.Radius(4), s.Background(a.agentColor(src)))
}

func (a *app) sidebar() {
	ui.Column().Style(fill).Children(func() {
		ui.Column().Style(s.Padding(12, 12, 8), s.Gap(8)).Children(func() {
			ui.SearchField(a.query).Placeholder("Search sessions").Label("Search sessions")
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				if len(a.sources) > 1 {
					options := []string{allAgents}
					for _, src := range a.sources {
						options = append(options, src.Name())
					}
					ui.Select(a.agent, options).Label("Agent").Style(s.Grow(1))
				} else {
					ui.Row().Style(s.Grow(1))
				}
				ui.Checkbox(a.mask, "Mask").Label("Mask private information").Tooltip("Hide credentials, paths and names")
			})
			a.sidebarStatus()
		})
		ui.Row().Style(s.Height(1), s.Background(s.Palette.Border))
		ui.List(a.rows, row.key, func(r row, lr ui.ListRow) {
			if r.project != nil {
				a.projectHeader(r.project)
			} else {
				a.sessionRow(r.session, lr)
			}
		}).
			Select(a.selected).
			Header(func(r row) bool { return r.project != nil }).
			RowLabel(func(r row) string {
				if r.session == nil {
					return ""
				}
				return a.v(r.session.Title) // 読み上げ・タイプして選ぶときの名前も伏せる
			}).
			Style(s.Grow(1), s.Padding(0, 0, 8)).
			Children(func() { // 行が無いときだけ出る
				ui.Show(func() bool { return !a.loading.Get() }, func() {
					ui.Column().Style(s.Padding(24, 16), s.Gap(4), s.Align(s.Center)).Children(func() {
						ui.Text("No sessions").Style(muted)
						ui.Show(func() bool { return a.query.Get() != "" || a.agent.Get() != allAgents }, func() {
							ui.Text("Try another search or agent").Style(small, muted)
						})
					})
				})
			})
	})
}

func (a *app) sidebarStatus() {
	ui.Dynamic(func() {
		switch err := a.loadErr.Get(); {
		case a.loading.Get():
			ui.Row().Style(inline).Children(func() {
				ui.Spinner().Label("Loading sessions")
				ui.Text("Loading sessions…").Style(small, muted)
			})
		case err != nil:
			ui.Text(a.masked(err.Error())).Tooltip(a.masked(err.Error())).Style(small, danger, s.MaxLines(2))
		default:
			ui.Text(func() string {
				_, n := a.countRows()
				return plural(n, "session")
			}).Style(small, muted)
		}
	})
}

// projectHeader はプロジェクトの見出し。ディレクトリ名を太字に、親のパスを薄く並べる
// (長いパスの末尾が省略で隠れないように)。
func (a *app) projectHeader(p *history.Project) {
	full := a.masked(shortPath(p.Path))
	split := func() (name, parent string) {
		text := full()
		name, parent = path.Base(text), path.Dir(text)
		if parent == "." || name == text {
			parent = ""
		}
		return name, parent
	}
	ui.Row().Tooltip(full).
		Style(s.Padding(12, 12, 4), s.Gap(6), s.Align(s.Baseline), s.Background(s.Palette.Background)).
		Children(func() {
			ui.Text(func() string { name, _ := split(); return name }).Style(small, bold, s.NoWrap(true), s.NoShrink(true))
			ui.Text(func() string { _, parent := split(); return parent }).Style(tiny, muted, oneRow, s.Shrink(1))
		})
}

func (a *app) sessionRow(ses *history.Session, r ui.ListRow) {
	ui.Column().Style(s.Padding(7, 12, 7, 16), s.Gap(3)).Children(func() {
		ui.Text(a.masked(ses.Title)).Style(s.MaxLines(2), s.LineHeight(1.25))
		ui.Row().Style(inline).Children(func() {
			meta := shortTime(ses.End, time.Now()) + " · " + plural(ses.Prompts, "prompt")
			if len(a.sources) > 1 {
				a.agentDot(ses.Source).Style(s.Dynamic(func() s.Attr {
					if r.Selected() { // アクセント色の背景でも見えるように
						return s.Of(s.BorderWidth(1), s.BorderColor(s.Palette.AccentText))
					}
					return s.Attr{}
				}))
				meta = ses.Source.Name() + " · " + meta
			}
			ui.Text(meta).Style(tiny, oneRow, s.Dynamic(func() s.Attr {
				if r.Selected() {
					// 選択行の背景は、一覧にフォーカスがあればアクセント色、無ければ灰色。
					// 文字色はリストが背景に合わせて決めるので、上書きせずに受け継ぐ
					return s.Attr{}
				}
				return muted
			}))
		})
	})
}

func (a *app) emptyState() {
	ui.Column().Style(fill, center, s.Gap(6)).Children(func() {
		ui.Text("Choose a session").Style(s.FontSize(16), bold, muted)
		ui.Show(func() bool { return !a.loading.Get() && a.loadErr.Get() == nil }, func() {
			ui.Text(func() string {
				projects, sessions := a.countRows()
				return fmt.Sprintf("%s in %s", plural(sessions, "session"), plural(projects, "project"))
			}).Style(small, muted)
		})
	})
}

// chip はヘッダーの小さな情報の札。
func chip[V ui.StringValue](text V, tooltip string, lead func()) {
	ui.Row().Tooltip(tooltip).Style(
		s.Gap(5), s.Align(s.Center), s.Padding(2, 8), s.Radius(999), s.Shrink(1),
		s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
	).Children(func() {
		if lead != nil {
			lead()
		}
		ui.Text(text).Style(tiny, oneRow)
	})
}

// conversation は 1 つのセッションの表示。セッションが変わると作り直される。
func (a *app) conversation(ses *history.Session) {
	const (
		loading = iota
		failed
		empty
		ready
	)
	// 直前のセッションの会話が残っている間は、読み込み中として扱う
	shown := ui.NewMemoFunc(a.shown, slices.Equal)
	state := ui.NewMemo(func() int {
		switch cv := a.convo.Get(); {
		case a.convoLoading.Get() || cv.session != ses:
			return loading
		case cv.err != nil:
			return failed
		case len(shown.Get()) == 0:
			return empty
		}
		return ready
	})
	busy := func() bool { return state.Get() == loading }

	ui.Column().Style(fill).Children(func() {
		a.header(ses, busy)
		ui.DynamicOn(state.Get, func(st int) {
			switch st {
			case loading:
				ui.Column().Style(s.Grow(1), center).Children(func() { ui.Spinner().Label("Loading conversation") })
			case failed:
				ui.Text(a.masked(a.convo.Peek().err.Error())).Style(danger, s.Padding(16, 20))
			case empty:
				ui.Column().Style(s.Grow(1), center).Children(func() { ui.Text("Nothing to show").Style(muted) })
			}
		})
		// 一覧は隠すだけで作り直さない。マスクの切り替えで読み直しても、読んでいた位置が残る
		ui.List(shown, func(it *item) int { return it.index }, func(it *item, _ ui.ListRow) {
			// 本文は幅を抑えて中央に置く
			ui.Row().Style(s.Justify(s.Center)).Children(func() {
				ui.Column().Style(s.Grow(1), s.MaxWidth(convoWidth)).Children(func() { a.entry(ses, it) })
			})
		}).
			Style(s.Grow(1), s.Padding(16, 24, 24), s.Gap(4)).
			Hidden(func() bool { return state.Get() != ready })
	})
}

func (a *app) header(ses *history.Session, busy func() bool) {
	c := ui.Current()
	copyText := func(text string) { // クリップボードには実際に使える値を入れ、表示は伏せる
		c.WriteClipboard(text)
		c.Toast("Copied: " + a.v(text))
	}
	ui.Column().Style(
		s.Padding(14, 20, 12), s.Gap(8), s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border),
	).Children(func() {
		ui.Text(a.masked(ses.Title)).Selectable().Style(s.FontSize(18), bold, s.MaxLines(2))
		ui.Row().Style(inline).Children(func() {
			chip(ses.Source.Name(), "Agent", func() { a.agentDot(ses.Source) })
			if ses.Cwd != "" {
				chip(a.masked(shortPath(ses.Cwd)), "Working directory", nil)
			}
			if ses.GitBranch != "" {
				chip(func() string { return "⎇ " + a.v(ses.GitBranch) }, "Git branch", nil)
			}
			start, end := ses.Start.Local(), ses.End.Local()
			layout := "15:04"
			if !sameDay(start, end) {
				layout = "01-02 15:04"
			}
			info := start.Format("2006-01-02 15:04") + " – " + end.Format(layout) + " · " + plural(ses.Prompts, "prompt")
			if ses.Size > 0 {
				info += " · " + humanSize(ses.Size)
			}
			ui.Text(info).Style(tiny, muted, oneRow, s.Shrink(1))
		})
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			if cmd := ses.Source.ResumeCommand(ses); cmd != "" {
				ui.Button("Copy resume command").Tooltip(a.masked(cmd)).OnClick(func() { copyText(cmd) })
			}
			ui.Button("Copy session ID").Tooltip(ses.ID).OnClick(func() { copyText(ses.ID) })
			// メニューの中身は開くたびに作られる
			ui.MenuButton("Copy as Markdown", func(m *ui.Menu) {
				for _, opt := range markdownChoices {
					m.Item(opt.label).Disabled(busy()).OnClick(func() { a.copyMarkdown(c, ses, opt.level, opt.label) })
				}
			})
			ui.Spacer()
			ui.Text("Show").Style(tiny, muted)
			ui.ToggleGroup(func() {
				a.kindToggle("Tools", history.KindTool, a.showTools, busy, "Show tool calls and their results")
				a.kindToggle("Thinking", history.KindThinking, a.showThinking, busy, "Show the agent's reasoning")
			})
		})
	})
}

// kindToggle は Tools / Thinking の表示の切り替え。件数を添え、オンのときはアクセント色にする。
func (a *app) kindToggle(label string, kind history.EntryKind, on *ui.Signal[bool], busy func() bool, tip string) {
	ui.Toggle(on, "").Label(label).Tooltip(tip).
		Style(s.Checked(s.Background(s.Palette.Accent.Alpha(0.14)), s.TextColor(s.Palette.Accent))).
		Children(func() {
			ui.Text(func() string {
				if busy() {
					return label
				}
				return fmt.Sprintf("%s  %d", label, a.convo.Get().counts[kind])
			})
		})
}

// speaker は発言の見出し (話し手と時刻)。
func speaker(name string, color s.Color, stamp string, lead func()) {
	ui.Row().Style(inline).Children(func() {
		if lead != nil {
			lead()
		}
		ui.Text(name).Style(small, bold, s.TextColor(color))
		ui.Text(stamp).Style(tiny, muted)
	})
}

func (a *app) entry(ses *history.Session, it *item) {
	stamp := it.Time.Local().Format("15:04:05")
	if !sameDay(it.Time.Local(), ses.Start.Local()) {
		stamp = it.Time.Local().Format("01-02 15:04:05")
	}
	accent, border := s.Palette.Accent, s.Palette.Border
	switch it.Kind {
	case history.KindUser:
		label := "You"
		if it.Queued {
			label = "You (while working)"
		}
		ui.Column().Style(
			s.Margin(8, 0, 4), s.Gap(6), s.Padding(10, 14, 12), s.Radius(10),
			s.Background(accent.Alpha(0.07)), s.BorderWidth(1), s.BorderColor(accent.Alpha(0.25)),
		).Children(func() {
			speaker(label, accent, stamp, nil)
			ui.Text(it.Text).Selectable().Style(s.LineHeight(1.4))
		})
	case history.KindAssistant:
		ui.Column().Style(s.Margin(8, 0, 4), s.Gap(6), s.Padding(2, 4)).Children(func() {
			speaker(ses.Source.AssistantName(), s.Palette.Text, stamp, func() { a.agentDot(ses.Source) })
			markdown.View(it.Text, &a.md)
		})
	case history.KindTool:
		icon, color := "⚙ ", muted
		if it.IsError {
			icon, color = "⚠ ", danger
		}
		ui.Collapsible(icon+it.Tool+"  "+history.OneLine(it.Text, 90), it.open, func() {
			ui.Column().Style(s.Gap(6), s.Padding(6, 0, 4, 4)).Children(func() {
				codeBlock(it.Text, s.Palette.Text, s.Palette.Surface, border)
				if it.Result != "" {
					fg, line := s.Palette.TextMuted, border
					if it.IsError {
						fg, line = s.Palette.Danger, s.Palette.Danger.Alpha(0.4)
					}
					codeBlock(it.Result, fg, s.Palette.Background, line)
				}
			})
		}).Style(small, color)
	case history.KindThinking:
		ui.Collapsible("💭 Thinking", it.open, func() {
			ui.Text(it.Text).Selectable().Style(
				small, muted, s.Italic(true), s.LineHeight(1.4),
				s.Margin(6, 0, 4, 4), s.Padding(2, 0, 2, 10), s.BorderWidth(0, 0, 0, 2), s.BorderColor(border),
			)
		}).Style(small, muted)
	case history.KindSummary:
		ui.Collapsible("📝 Summary of the earlier conversation", it.open, func() {
			ui.Text(it.Text).Selectable().Style(small, s.LineHeight(1.4), s.Padding(6, 0, 4, 4))
		}).Style(small, muted)
	case history.KindNotice:
		ui.Row().Style(s.Justify(s.Center)).Children(func() {
			ui.Text(history.OneLine(it.Text, 200)).Style(tiny, muted, s.Padding(2, 10), s.Radius(999), s.Background(s.Palette.Surface))
		})
	}
}

// codeBlock は等幅の枠付きの文字列 (ツールの入力と結果)。
func codeBlock(text string, fg, bg, border s.Color) {
	ui.Text(text).Selectable().Style(
		s.Font("monospace"), s.FontSize(11.5), s.LineHeight(1.35), s.TextColor(fg),
		s.Padding(8, 10), s.Radius(6), s.Background(bg), s.BorderWidth(1), s.BorderColor(border),
	)
}

func sameDay(x, y time.Time) bool {
	return x.Year() == y.Year() && x.YearDay() == y.YearDay()
}

// shortTime はサイドバー用の短い日時。今日なら時刻だけ、今年なら年を省く。
func shortTime(at, now time.Time) string {
	at, now = at.Local(), now.Local()
	switch {
	case sameDay(at, now):
		return "Today " + at.Format("15:04")
	case sameDay(at, now.AddDate(0, 0, -1)):
		return "Yesterday " + at.Format("15:04")
	case at.Year() == now.Year():
		return at.Format("Jan 2 15:04")
	}
	return at.Format("2006-01-02")
}

// --- helpers ---

func shortPath(p string) string {
	if home, _ := os.UserHomeDir(); home != "" && strings.HasPrefix(p, home+string(filepath.Separator)) {
		return "~" + p[len(home):]
	}
	return p
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}

func humanSize(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.0f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}

// options はコマンドラインの指定。取得元を足すときはここに保存先のフラグを足す。
type options struct {
	claudeRoot string
	codexRoot  string
	devinRoot  string
	ocRoot     string
	agyRoot    string
	mask       bool
	maskWords  string
}

// sources は表示する取得元の一覧。新しいエージェントはここに足す。
func sources(opt options) []history.Source {
	return []history.Source{
		claudecode.New(opt.claudeRoot),
		codex.New(opt.codexRoot),
		devin.New(opt.devinRoot),
		opencode.New(opt.ocRoot),
		agy.New(opt.agyRoot),
	}
}

func main() {
	var opt options
	flag.StringVar(&opt.claudeRoot, "claude-root", claudecode.DefaultRoot(), "directory of Claude Code projects")
	flag.StringVar(&opt.codexRoot, "codex-root", codex.DefaultRoot(), "Codex home directory (contains sessions and archived_sessions)")
	flag.StringVar(&opt.devinRoot, "devin-root", devin.DefaultRoot(), "Devin data directory (contains cli/sessions.db)")
	flag.StringVar(&opt.ocRoot, "opencode-root", opencode.DefaultRoot(), "OpenCode data directory (contains opencode.db)")
	flag.StringVar(&opt.agyRoot, "agy-root", agy.DefaultRoot(), "Antigravity CLI data directory (contains brain)")
	flag.BoolVar(&opt.mask, "mask", true, "mask credentials and private information on start (toggle in the window)")
	flag.StringVar(&opt.maskWords, "mask-words", "", "comma-separated extra words to mask, such as a GitHub username or company name")
	flag.Parse()

	a := newApp(sources(opt))
	a.mask.Set(opt.mask)
	var words []string
	for _, w := range strings.Split(opt.maskWords, ",") {
		if w = strings.TrimSpace(w); w != "" {
			words = append(words, w)
		}
	}
	a.redactor = redact.FromEnvironment(words)
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
			Title:   "Agent History",
			Width:   1100,
			Height:  760,
			Content: ui.View(a.view),
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
