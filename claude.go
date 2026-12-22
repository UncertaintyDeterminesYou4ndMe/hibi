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
		if a.readClaude() {
			if panel := a.currentPanel(); panel != nil && a.panelShown.Load() {
				panel.Update(func() {})
			}
		}
		time.Sleep(claudeRefresh)
	}
}

// readClaude reads the sessions, and reports whether they changed. Not on
// the main thread: it takes a few tenths of a second.
func (a *app) readClaude() bool {
	home, err := os.UserHomeDir()
	if err != nil {
		return false
	}
	sessions := claude.Sessions(filepath.Join(home, ".claude"), processAlive)
	old := a.claudeSessions.Swap(&sessions)
	return old == nil || !slices.Equal(*old, sessions)
}

// claudeView is the sessions sorted for the panel: those that wait, and how
// many run or were left open.
type claudeView struct {
	waiting                   []claude.Session // Asking, then Stopped
	asking, running, leftOpen int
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
			v.waiting = append(v.waiting, s)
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

// claudeLine is the summary. With a list to show it is a disclosure, as
// macOS draws them: the arrow before the name points at it while closed, and
// turns to point down at the list as it opens. Without one it is only text.
func (a *app) claudeLine(c *ui.Context, p palette, v claudeView) {
	summary := v.summary()
	if summary == "" {
		return
	}
	// The arrow is on the check circles' column, the name on the tasks' text.
	var line ui.Element
	arrow := p.Faint
	if v.lists() {
		line = ui.ButtonBase(c.Key("claude")).Label(locales.ClaudeSessions()).Expanded(a.showClaude)
		if line.Hovered() {
			arrow = p.Ink
			line.Background(p.Hover)
		}
	} else {
		line = ui.Row(c.Key("claude-text")).AlignItems(ui.Center)
	}
	line.FillWidth().Height(rowHeight).Padding(0, edge, 0, iconAxis-control/2)
	line.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			box := ui.Box(c.Key("arrow")).Size(control, control).Center()
			if v.lists() {
				turn := float32(0)
				if a.showClaude {
					turn = 90
				}
				box.Rotate(box.Animate("turn", turn, 180*time.Millisecond))
				box.Children(func() { glyph(c, "chevron.right", icons.chevronRight, 10, arrow) })
			}
			ui.Text(c, "Claude Code").FontSize(textSmall).FontWeight(600).TextColor(p.Muted).Padding(0, 8, 0, 4)
			color := p.Muted
			if v.asking > 0 {
				color = p.Ink
			}
			ui.Text(c, summary).Grow(1).FontSize(textSmall).TextColor(color).MaxLines(1).Ellipsis("…")
		})
	})
	if v.lists() && line.Clicked() {
		a.showClaude = !a.showClaude
	}
	rule(c, p)
}

// claudeList is the sessions that wait, each with the question it asks or
// what it said last, so that the user need not open one to know what it is
// about.
func (a *app) claudeList(c *ui.Context, p palette, v claudeView, now time.Time) {
	ui.Column(c.Key("claude-list")).Gap(rowGap).Children(func() {
		for _, s := range v.waiting {
			a.claudeRow(c, p, s, now)
		}
		if v.leftOpen > 0 {
			ui.Text(c, locales.ClaudeLeftOpen(v.leftOpen)).FontSize(textSmall).TextColor(p.Muted).Padding(4, inset, 0, iconAxis+control/2+4-inset)
		}
	})
}

func (a *app) claudeRow(c *ui.Context, p palette, s claude.Session, now time.Time) {
	row := ui.Row(c.Key("claude-"+s.ID)).Padding(6, inset).Gap(2).AlignItems(ui.Start)
	row = taskCard(row, p, row.Hovered(), false)
	row.Children(func() {
		// Its mark on the check circles' column, its text on the tasks'.
		ui.Box(c).Size(iconAxis+control/2-2*inset, 18).Padding(0, 0, 0, iconAxis-control/2-2*inset).Center().Children(func() {
			mark := ui.Box(c).Size(7, 7).Radius(3.5)
			if s.State == claude.Asking {
				mark.Background(p.Ink)
			} else {
				mark.Border(1.5, p.Faint)
			}
		})
		ui.Column(c).Grow(1).Gap(2).Padding(0, 0, 0, 2).Children(func() {
			ui.Text(c, s.Title).FontSize(textTitle).TextColor(p.Ink).MaxLines(1).Ellipsis("…")
			color := p.Muted
			if s.State == claude.Asking {
				color = p.Ink
			}
			ui.Text(c, s.Last).FontSize(textSmall).TextColor(color).MaxLines(2).Ellipsis("…")
			ui.Text(c, s.Dir+" · "+ago(now.Sub(s.Since))).FontSize(textSmall).TextColor(p.Muted).MaxLines(1).Ellipsis("…")
		})
		ui.Box(c).Size(control, control).Children(func() {
			if row.Hovered() && iconButton(c, "xmark", icons.close, locales.ClaudeHide(), p).Clicked() {
				if a.claudeHidden == nil {
					a.claudeHidden = map[string]time.Time{}
				}
				a.claudeHidden[s.ID] = s.Since
			}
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
