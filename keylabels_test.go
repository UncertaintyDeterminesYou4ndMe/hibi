package main

import "testing"

func TestHotkeyLabel(t *testing.T) {
	for _, tc := range []struct{ hotkey, goos, want string }{
		{"Ctrl+Alt+H", "darwin", "⌃⌥H"},
		{"Ctrl+Alt+H", "windows", "Ctrl+Alt+H"},
		{"cmd+shift+space", "darwin", "⌘⇧Space"},
		{"CmdOrCtrl+Shift+k", "darwin", "⌘⇧K"},
		{"CmdOrCtrl+Shift+K", "windows", "Ctrl+Shift+K"},
	} {
		if got := hotkeyLabel(tc.hotkey, tc.goos); got != tc.want {
			t.Errorf("hotkeyLabel(%q, %s) = %q, want %q", tc.hotkey, tc.goos, got, tc.want)
		}
	}
}

func TestKeysFor(t *testing.T) {
	if got := keysFor("darwin").cmdEnter; got != "⌘↩" {
		t.Errorf("macOS ⌘↩ = %q", got)
	}
	if got := keysFor("windows").cmdEnter; got != "Ctrl+Enter" {
		t.Errorf("Windows Ctrl+Enter = %q", got)
	}
}

func TestDisplayPath(t *testing.T) {
	for _, tc := range []struct{ path, home, goos, want string }{
		{"/Users/a/todos.md", "/Users/a", "darwin", "~/todos.md"},
		{"/Users/a/notes/todos.md", "/Users/a", "linux", "~/notes/todos.md"},
		{"/tmp/todos.md", "/Users/a", "darwin", "/tmp/todos.md"},
		{"/Users/a/todos.md", "", "darwin", "/Users/a/todos.md"},
		{`C:\Users\a\todos.md`, `C:\Users\a`, "windows", `C:\Users\a\todos.md`},
	} {
		if got := displayPath(tc.path, tc.home, tc.goos); got != tc.want {
			t.Errorf("displayPath(%q, %q, %s) = %q, want %q", tc.path, tc.home, tc.goos, got, tc.want)
		}
	}
}
