package main

import (
	"image/png"
	"os"
	"testing"
	"time"

	"github.com/UncertaintyDeterminesYou4ndMe/hibi/internal/claude"
	"github.com/UncertaintyDeterminesYou4ndMe/hibi/internal/todo"
	"github.com/UncertaintyDeterminesYou4ndMe/hibi/locales"
	"github.com/egoist/mygo/ui"
)

// savePNG writes what the panel shows to the file env names, to look at.
func savePNG(t *testing.T, tt *ui.Tester, env string) {
	t.Helper()
	path := os.Getenv(env)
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

func TestPanelClaudeSessions(t *testing.T) {
	a, tt := newPanelTestApp(t)
	for _, text := range []string{"给自己的 owner 表补上数据质量", "kafka 延时行情使用新服务对接"} {
		if err := a.store.Add(text, todo.Today); err != nil {
			t.Fatal(err)
		}
	}
	tt.Frame()
	if tt.HasText("Claude Code") {
		t.Fatal("a line on Claude Code without any session")
	}
	now := time.Now()
	since := func(d time.Duration) time.Time { return now.Add(-d) }
	set := func(sessions ...claude.Session) {
		a.claudeSessions.Store(&sessions)
		a.syncSoon()
		tt.Frame()
	}
	asking := claude.Session{ID: "a", Title: "要闻热度物化视图", Dir: "bi-statistics-server", State: claude.Asking, Since: since(4 * time.Hour),
		Last: "要不要我给这几个接口各补一条请求日志（用户数、过滤条件、返回条数、耗时），还是先不加？"}
	stopped := claude.Session{ID: "b", Title: "gRPC 接口接入 Longbridge 网关", Dir: "bi-statistics-server", State: claude.Stopped, Since: since(12 * time.Minute),
		Last: "发布时 pod 会重启一轮，批跑停一两分钟后自动从当前进度接着跑。"}
	old := claude.Session{ID: "c", Title: "很久以前", Dir: "code", State: claude.Asking, Since: since(200 * time.Hour), Last: "还要吗？"}
	running := claude.Session{ID: "d", Title: "在跑的", Dir: "hibi", State: claude.Running, Since: since(200 * time.Hour)}
	set(asking, old, stopped, running)
	const summary = "1 个在问你 · 1 个停了 · 1 个在跑"
	if !tt.HasText(summary) {
		t.Fatalf("texts=%q", tt.Texts())
	}
	if tt.HasText(asking.Title) {
		t.Fatal("the list shows before a click")
	}
	savePNG(t, tt, "HIBI_CLAUDE_PNG")
	if err := tt.Click(summary); err != nil {
		t.Fatal(err)
	}
	tt.Advance(60 * time.Millisecond)
	savePNG(t, tt, "HIBI_CLAUDE_TURN_PNG") // the arrow on its way down
	tt.Advance(time.Second)
	if !tt.HasText(asking.Title) || !tt.HasText(asking.Last) || !tt.HasText(stopped.Title) || !tt.HasText("另有 1 个开着，超过一天没动") {
		t.Fatalf("texts=%q", tt.Texts())
	}
	if tt.HasText(old.Title) || tt.HasText(running.Title) {
		t.Fatalf("lists what does not wait: %q", tt.Texts())
	}
	r, _ := tt.Find(asking.Title)
	tt.MoveTo(ui.Point{X: r.X + 4, Y: r.Y + 4})
	savePNG(t, tt, "HIBI_CLAUDE_OPEN_PNG")
	if err := tt.Click(locales.ClaudeHide()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tt.HasText(asking.Title) || !tt.HasText("1 个停了 · 1 个在跑") {
		t.Fatalf("still shows a hidden session: %q", tt.Texts())
	}
	asking.Since = since(time.Minute) // it went on, and asks again
	set(asking, stopped)
	if !tt.HasText(asking.Title) {
		t.Fatalf("a hidden session stays hidden: %q", tt.Texts())
	}

	// Sessions that only run have no list: the line opens nothing.
	a.view.showClaude.Set(false)
	set(running)
	r, ok := tt.Find("1 个在跑")
	if !ok {
		t.Fatalf("texts=%q", tt.Texts())
	}
	if tt.ClickAt(ui.Point{X: r.X + 4, Y: r.Y + 4}); a.view.showClaude.Peek() {
		t.Fatal("the line opens an empty list")
	}
	savePNG(t, tt, "HIBI_CLAUDE_RUN_PNG")
}
