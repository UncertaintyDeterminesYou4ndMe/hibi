package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/UncertaintyDeterminesYou4ndMe/hibi/internal/claude"
	"github.com/UncertaintyDeterminesYou4ndMe/hibi/locales"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The panel says on one line how many of the open Claude Code sessions wait
// for the user, and lists them on a click. It is there to look at between two
// tasks, not to interrupt one: nothing notifies, and the menu bar stays as it
// is.

const (
	// claudeRefresh is how often the sessions are read while the panel shows.
	claudeRefresh = 15 * time.Second
	// claudeStale is the age from which a session that does nothing counts as
	// left open rather than waiting.
	claudeStale = 24 * time.Hour
)

// watchClaude reads the sessions while the panel shows, from its opening on.
// It runs on a goroutine of its own, and ends as the panel closes or opens
// again (run).
func (a *app) watchClaude(run uint64) {
	for a.panelShown.Load() && a.claudeRun.Load() == run {
		a.readClaude()
		a.syncSoon() // the times since change even where the sessions did not
		time.Sleep(claudeRefresh)
	}
}

// readClaude reads the sessions. Not on the main thread: it takes a few
// tenths of a second.
func (a *app) readClaude() {
	home, err := os.UserHomeDir()
	if err != nil {
		return
	}
	sessions := claude.Sessions(filepath.Join(home, ".claude"), processAlive)
	a.claudeSessions.Store(&sessions)
}

// claudeView is the sessions sorted for the panel: those that wait, and how
// many run or were left open.
type claudeView struct {
	waiting                   []waitingSession // Asking, then Stopped
	asking, running, leftOpen int
}

// waitingSession is a session that waits, and for how long, as ago says it.
type waitingSession struct {
	claude.Session
	ago string
}

func (v claudeView) equal(o claudeView) bool {
	return v.asking == o.asking && v.running == o.running && v.leftOpen == o.leftOpen && slices.Equal(v.waiting, o.waiting)
}

func (a *app) claudeNow(now time.Time) claudeView {
	var v claudeView
	sessions := a.claudeSessions.Load()
	if sessions == nil {
		return v
	}
	for _, s := range *sessions {
		switch {
		case s.State == claude.Running:
			v.running++
		case now.Sub(s.Since) >= claudeStale:
			v.leftOpen++
		case a.claudeHidden[s.ID].Equal(s.Since):
		default:
			v.waiting = append(v.waiting, waitingSession{s, ago(now.Sub(s.Since))})
			if s.State == claude.Asking {
				v.asking++
			}
		}
	}
	return v
}

// summary is the line of the panel, "" with nothing to say.
func (v claudeView) summary() string {
	var parts []string
	if v.asking > 0 {
		parts = append(parts, locales.ClaudeAsking(v.asking))
	}
	if n := len(v.waiting) - v.asking; n > 0 {
		parts = append(parts, locales.ClaudeStopped(n))
	}
	if v.running > 0 {
		parts = append(parts, locales.ClaudeRunning(v.running))
	}
	return strings.Join(parts, " · ")
}

// lists reports whether the list under the line has anything to show: with
// sessions that only run, it has not.
func (v claudeView) lists() bool { return len(v.waiting)+v.leftOpen > 0 }

var (
	claudeRow   = s.Of(s.Width(s.Fill), s.Height(rowHeight), s.Padding(0, edge, 0, iconAxis-control/2), s.Align(s.Center), quick)
	claudeOpens = s.Hover(s.Background(pal.Hover))
	arrowDown   = s.Rotate(90)
)

// claudeLine is the summary. With a list to show it is a disclosure, as
// macOS draws them: the arrow before the name points at it while closed, and
// turns to point down at the list as it opens. Without one it is only text.
func (a *app) claudeLine() {
	v := a.view
	summary := ui.NewMemo(func() string { return v.claude.Get().summary() })
	lists := func() bool { return v.claude.Get().lists() }
	hovered := ui.NewSignal(false)
	line := func() {
		// The arrow is on the check circles' column, the name on the tasks' text.
		ui.Box().Style(square, s.NoShrink(true), turn, s.When(v.showClaude, arrowDown)).Children(func() {
			ui.Show(lists, func() {
				glyph("chevron.right", icons.chevronRight, 10, func() s.Color {
					if hovered.Get() {
						return pal.Ink
					}
					return pal.Faint
				})
			})
		})
		ui.Text("Claude Code").Style(heading, s.Padding(0, 8, 0, 4), s.NoShrink(true))
		ui.Text(summary).Style(note, s.Grow(1), oneLine, s.TextColor(func() s.Color {
			if v.claude.Get().asking > 0 {
				return pal.Ink
			}
			return pal.Muted
		}))
	}
	ui.Show(func() bool { return summary.Get() != "" }, func() {
		ui.Show(lists, func() {
			ui.ButtonBase().Label(locales.ClaudeSessions).Expanded(v.showClaude).OnHover(hovered.Set).
				OnClick(func() { v.showClaude.Set(!v.showClaude.Peek()) }).Style(claudeRow, claudeOpens).Children(line)
		}, func() {
			ui.Row().Style(claudeRow).Children(line)
		})
		rule()
	})
}

// claudeList is the sessions that wait, each with the question it asks or
// what it said last, so that the user need not open one to know what it is
// about.
func (a *app) claudeList() {
	v := a.view
	ui.Show(func() bool { return v.showClaude.Get() && v.claude.Get().lists() }, func() {
		ui.Column().Style(s.Padding(inset), s.Gap(rowGap)).Children(func() {
			ui.ForStore(func() []waitingSession { return v.claude.Get().waiting },
				func(w waitingSession) string { return w.ID }, a.claudeSession)
			ui.Show(func() bool { return v.claude.Get().leftOpen > 0 }, func() {
				ui.Text(func() string { return locales.ClaudeLeftOpen(v.claude.Get().leftOpen) }).
					Style(note, s.Padding(4, inset, 0, iconAxis+control/2+4-inset))
			})
		})
		rule()
	})
}

var (
	claudeMark       = s.Of(s.Width(7), s.Height(7), s.Radius(3.5), s.BorderWidth(1.5), s.BorderColor(pal.Faint))
	claudeMarkAsking = s.Of(s.Background(pal.Ink), s.BorderColor(pal.Ink))
)

func (a *app) claudeSession(w *ui.Store[waitingSession]) {
	asking := w.Select(func(w *waitingSession) bool { return w.State == claude.Asking })
	ui.Row().Group().Style(rowFill, s.Padding(6, inset), s.Gap(2), s.Align(s.Start), glide, s.Exit(s.Opacity(0))).Children(func() {
		// Its mark on the check circles' column, its text on the tasks'.
		ui.Box().Style(s.Width(iconAxis+control/2-2*inset), s.Height(18), s.NoShrink(true), centered,
			s.Padding(0, 0, 0, iconAxis-control/2-2*inset)).Children(func() {
			ui.Box().Style(claudeMark, s.When(asking, claudeMarkAsking))
		})
		ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(2), s.Padding(0, 0, 0, 2)).Children(func() {
			ui.Text(w.Select(func(w *waitingSession) string { return w.Title })).Style(titleText, oneLine)
			ui.Text(w.Select(func(w *waitingSession) string { return w.Last })).
				Style(note, s.MaxLines(2), s.When(asking, s.TextColor(pal.Ink)))
			ui.Text(w.Select(func(w *waitingSession) string { return w.Dir + " · " + w.ago })).Style(note, oneLine)
		})
		iconButton("xmark", icons.close, locales.ClaudeHide).TabStop(false).Style(rowAction, s.NoShrink(true)).OnClick(func() {
			hide := w.Peek()
			if a.claudeHidden == nil {
				a.claudeHidden = map[string]time.Time{}
			}
			a.claudeHidden[hide.ID] = hide.Since
			a.sync()
		})
	})
}

// ago is a time under a day, as "12m" or "3h".
func ago(d time.Duration) string {
	if d < time.Hour {
		return fmt.Sprintf("%dm", max(0, int(d/time.Minute)))
	}
	return fmt.Sprintf("%dh", int(d/time.Hour))
}
