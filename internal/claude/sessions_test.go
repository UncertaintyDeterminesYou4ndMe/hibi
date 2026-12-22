package claude

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func write(t *testing.T, path, contents string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
}

func text(s string) string {
	b, _ := json.Marshal(s)
	return `{"type":"assistant","message":{"content":[{"type":"text","text":` + string(b) + `}]}}` + "\n"
}

const (
	user = `{"type":"user","message":{"content":"好"}}` + "\n"
	ask  = `{"type":"assistant","message":{"content":[{"type":"tool_use","name":"AskUserQuestion","input":{"questions":[{"question":"用哪个库？"}]}}]}}` + "\n"
	bash = `{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Bash","input":{"command":"ls"}}]}}` + "\n"
)

func TestSessions(t *testing.T) {
	dir := t.TempDir()
	add := func(pid int, id, status, kind, log string) {
		write(t, filepath.Join(dir, "sessions", fmt.Sprint(pid, ".json")), fmt.Sprintf(
			`{"pid":%d,"sessionId":%q,"cwd":"/code/hibi","kind":%q,"name":"标题 %s","status":%q,"statusUpdatedAt":%d}`, pid, id, kind, id, status, pid*1000))
		if log != "" {
			write(t, filepath.Join(dir, "projects", "-code-hibi", id+".jsonl"), log)
		}
	}
	add(1, "stopped", "idle", "interactive", text("改好了。\n\n测试**全过**，见 [PR](https://example.com)。"))
	add(2, "asking", "idle", "interactive", user+text("两种做法。\n\n我倾向第一种。要我提交吗？会重启一次。"))
	add(3, "running", "busy", "interactive", text("要继续吗？")+user+bash)
	add(4, "choice", "busy", "interactive", text("先问一下")+ask)
	add(5, "answered", "busy", "interactive", ask+user)
	add(6, "permission", "waiting", "interactive", text("我来装")+bash)
	add(7, "dead", "idle", "interactive", text("在吗？"))
	add(8, "background", "idle", "bg", text("在吗？"))
	add(9, "empty", "idle", "interactive", "")
	add(10, "new", "idle", "interactive", user)
	write(t, filepath.Join(dir, "sessions", "11.json"), "{not json")

	var got []string
	for _, s := range Sessions(dir, func(pid int) bool { return pid != 7 }) {
		if s.Title != "标题 "+s.ID || s.Dir != "hibi" || s.Since.After(time.UnixMilli(10000)) {
			t.Errorf("session=%+v", s)
		}
		got = append(got, fmt.Sprint(s.State, " ", s.ID, " ", s.Last))
	}
	want := []string{
		"0 permission 我来装", "0 choice 用哪个库？", "0 asking 我倾向第一种。要我提交吗？",
		"1 stopped 测试全过，见 PR。",
		"2 answered ", "2 running ",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if s := Sessions(filepath.Join(dir, "none"), func(int) bool { return true }); s != nil {
		t.Errorf("without Claude Code: %v", s)
	}
}

// The last text can be far before the end, behind the output of tools.
func TestReadLastPastLongOutput(t *testing.T) {
	path := filepath.Join(t.TempDir(), "log.jsonl")
	output := `{"type":"user","message":{"content":"` + strings.Repeat("x", 600<<10) + `"}}` + "\n"
	write(t, path, text("更早的")+text("最后一句")+output)
	if got := readLast(path); got.text != "最后一句" {
		t.Fatalf("last=%q", got.text)
	}
}
