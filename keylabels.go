package main

import (
	"path/filepath"
	"strings"
)

// keyLabels are the names the help gives the panel's keys: the symbols
// macOS prints on its keys and menus, and the names on the keys of a PC
// keyboard elsewhere, where ui.Cmd is Control.
type keyLabels struct {
	enter, altEnter, cmdEnter, cmdDelete, cmdArrows string
}

func keysFor(goos string) keyLabels {
	if goos == "darwin" {
		return keyLabels{enter: "↩", altEnter: "⌥↩", cmdEnter: "⌘↩", cmdDelete: "⌘⌫", cmdArrows: "⌘↑↓"}
	}
	return keyLabels{enter: "Enter", altEnter: "Alt+Enter", cmdEnter: "Ctrl+Enter", cmdDelete: "Ctrl+Backspace", cmdArrows: "Ctrl+↑↓"}
}

// macModifiers are the symbols of the modifiers MyGo's accelerators name.
var macModifiers = map[string]string{
	"control": "⌃", "ctrl": "⌃",
	"alt": "⌥", "option": "⌥", "altgr": "⌥",
	"shift":   "⇧",
	"command": "⌘", "cmd": "⌘", "super": "⌘", "meta": "⌘", "win": "⌘",
	"commandorcontrol": "⌘", "cmdorctrl": "⌘",
}

// hotkeyLabel is how the help names a global shortcut written as in
// settings.json ("Ctrl+Alt+H"): in the symbols of macOS there (⌃⌥H), and
// as written elsewhere, with CmdOrCtrl named as the Ctrl it is.
func hotkeyLabel(hotkey, goos string) string {
	parts := strings.Split(hotkey, "+")
	if goos != "darwin" {
		for i, part := range parts {
			switch strings.ToLower(part) {
			case "cmdorctrl", "commandorcontrol":
				parts[i] = "Ctrl"
			}
		}
		return strings.Join(parts, "+")
	}
	var b strings.Builder
	for i, part := range parts {
		if symbol, ok := macModifiers[strings.ToLower(part)]; ok && i < len(parts)-1 {
			b.WriteString(symbol)
		} else if part != "" {
			b.WriteString(strings.ToUpper(part[:1]) + part[1:]) // h as H, space as Space
		}
	}
	return b.String()
}

// displayPath is how the help names a file: from ~ on macOS and Linux, and
// in full on Windows, where ~ means nothing to the user.
func displayPath(path, home, goos string) string {
	if goos == "windows" || home == "" {
		return path
	}
	rel, err := filepath.Rel(home, path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, "../") {
		return path
	}
	return "~/" + filepath.ToSlash(rel)
}
