// Package claude reads which Claude Code sessions are open on this computer
// and which of them wait for the user, from the files Claude Code keeps in
// ~/.claude. It only reads them. Their format is Claude Code's own and may
// change with any version: what does not read as expected is left out.
package claude

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// State is what an open session does.
type State int

const (
	// Asking waits for an answer: its last message ends with a question, or
	// it asks for a choice or a permission.
	Asking State = iota
	// Stopped finished its turn without a question.
	Stopped
	// Running works.
	Running
)

// Session is an open session.
type Session struct {
	ID    string
	Title string
	Dir   string // the last element of its working directory
	State State
	Since time.Time // when it took State
	// Last is the question an Asking session ends with, or the start of the
	// last paragraph of a Stopped one, without Markdown.
	Last string
}

// sessionFile is ~/.claude/sessions/<pid>.json, one for each running Claude
// Code.
type sessionFile struct {
	PID             int    `json:"pid"`
	SessionID       string `json:"sessionId"`
	CWD             string `json:"cwd"`
	Kind            string `json:"kind"`
	Name            string `json:"name"`
	Status          string `json:"status"`
	StatusUpdatedAt int64  `json:"statusUpdatedAt"` // Unix milliseconds
}

// Sessions lists the open sessions the user talks to, in the order of State
// and the latest first. dir is ~/.claude; alive reports whether a process
// runs. Sessions without a message yet are left out.
func Sessions(dir string, alive func(pid int) bool) []Session {
	files, _ := filepath.Glob(filepath.Join(dir, "sessions", "*.json"))
	var out []Session
	for _, file := range files {
		contents, err := os.ReadFile(file)
		if err != nil {
			continue
		}
		var f sessionFile
		if json.Unmarshal(contents, &f) != nil || f.SessionID == "" || f.Kind != "interactive" || !alive(f.PID) {
			continue
		}
		logs, _ := filepath.Glob(filepath.Join(dir, "projects", "*", f.SessionID+".jsonl"))
		if len(logs) == 0 {
			continue
		}
		last := readLast(logs[0])
		s := Session{ID: f.SessionID, Title: f.Name, Dir: filepath.Base(f.CWD), Since: time.UnixMilli(f.StatusUpdatedAt)}
		question := lastQuestion(last.text)
		switch {
		case last.choice != "":
			s.State, s.Last = Asking, last.choice
		case f.Status == "busy":
			s.State = Running
		case f.Status != "idle":
			s.State, s.Last = Asking, lastParagraph(last.text) // a permission, or the like
		case question != "":
			s.State, s.Last = Asking, question
		default:
			s.State, s.Last = Stopped, lastParagraph(last.text)
		}
		if s.State == Stopped && s.Last == "" {
			continue // nothing said yet
		}
		out = append(out, s)
	}
	slices.SortStableFunc(out, func(a, b Session) int {
		if a.State != b.State {
			return int(a.State) - int(b.State)
		}
		return b.Since.Compare(a.Since)
	})
	return out
}

// lastMessage is the end of a session's log: the last text Claude wrote, and
// the choice it asks for and has no answer to yet.
type lastMessage struct{ text, choice string }

// readLast reads a log from its end: logs grow to gigabytes.
func readLast(path string) lastMessage {
	f, err := os.Open(path)
	if err != nil {
		return lastMessage{}
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return lastMessage{}
	}
	var last lastMessage
	for _, tail := range []int64{256 << 10, 4 << 20} {
		at := max(0, info.Size()-tail)
		contents, err := io.ReadAll(io.NewSectionReader(f, at, info.Size()-at))
		if err != nil {
			return lastMessage{}
		}
		if last = parseLast(contents); last.text != "" || at == 0 {
			break
		}
	}
	return last
}

func parseLast(contents []byte) lastMessage {
	type block struct {
		Type  string `json:"type"`
		Text  string `json:"text"`
		Name  string `json:"name"`
		Input struct {
			Questions []struct {
				Question string `json:"question"`
			} `json:"questions"`
		} `json:"input"`
	}
	var last lastMessage
	newest := true // no message of the conversation seen yet
	lines := bytes.Split(contents, []byte("\n"))
	for _, line := range slices.Backward(lines) {
		if !bytes.Contains(line, []byte(`"message"`)) {
			continue
		}
		var entry struct {
			Type        string `json:"type"`
			IsSidechain bool   `json:"isSidechain"`
			IsMeta      bool   `json:"isMeta"`
			Message     struct {
				Content json.RawMessage `json:"content"`
			} `json:"message"`
		}
		if json.Unmarshal(line, &entry) != nil || entry.IsSidechain || entry.IsMeta || entry.Type != "assistant" && entry.Type != "user" {
			continue
		}
		if entry.Type == "user" {
			newest = false
			continue
		}
		var blocks []block
		_ = json.Unmarshal(entry.Message.Content, &blocks) // odd ones read as empty
		for _, b := range slices.Backward(blocks) {
			if newest && b.Type == "tool_use" && b.Name == "AskUserQuestion" && len(b.Input.Questions) > 0 {
				last.choice = plain(b.Input.Questions[0].Question)
			}
			if b.Type == "text" && strings.TrimSpace(b.Text) != "" {
				last.text = b.Text
				return last
			}
		}
		newest = false
	}
	return last
}

var (
	link     = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
	sentence = regexp.MustCompile(`[^。！？!?]*[。！？!?]*`)
)

// plain takes the Markdown out of a line.
func plain(text string) string {
	text = link.ReplaceAllString(text, "$1")
	text = strings.NewReplacer("**", "", "`", "").Replace(text)
	return strings.Join(strings.Fields(strings.TrimLeft(text, "#>-* ")), " ")
}

func lastParagraph(text string) string {
	paragraphs := strings.Split(strings.TrimSpace(text), "\n")
	return plain(paragraphs[len(paragraphs)-1])
}

// lastQuestion returns the last question of the last paragraph, or "". A
// short one, as "Which one?", comes with the sentence before it.
func lastQuestion(text string) string {
	const short = 12
	sentences := sentence.FindAllString(lastParagraph(text), -1)
	for i, s := range slices.Backward(sentences) {
		if !strings.ContainsAny(s, "？?") {
			continue
		}
		if i > 0 && len([]rune(s)) < short {
			s = sentences[i-1] + s
		}
		return strings.TrimSpace(s)
	}
	return ""
}
