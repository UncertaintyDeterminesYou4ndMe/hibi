package main

import (
	"fmt"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/UncertaintyDeterminesYou4ndMe/hibi/internal/todo"
	"github.com/UncertaintyDeterminesYou4ndMe/hibi/locales"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"
)

// The panel lines up on three columns. Its section headings, quadrant
// marks, status and toolbar start at edge. The hamster, the check circles
// and the quick-add plus are centered on iconAxis. Task text and the
// quick-add text start 2 past the check's box, at 48. A row is inset in
// the list and has inset of padding; the quadrant mark (2 wide) and the
// check's box follow 2 apart.
const iconAxis = inset + inset + 2 + 2 + control/2

func (a *app) panelView(c *ui.Context) {
	if !c.WindowHidden() {
		a.panelDrawn.Store(true) // drawWhenShown
	}
	p := applyPalette(c)
	paper := paperColor(c, p)
	c.Root().Background(paper)
	ui.Column(c).Fill().Width(panelWidth).Background(paper).Children(func() {
		data := a.store.Snapshot()
		timer := a.pomodoro.Snapshot()
		tasks := a.visibleTasks(data)
		a.listFocused = a.listHandle.FocusWithin(c)
		a.headerView(c, p, data, timer)
		rule(c, p)
		if a.showSettings {
			// Taller than the panel may grow: it scrolls, as the list does.
			ui.Scroll(c).Grow(1).MinHeight(0).MaxHeight(560).Children(func() {
				a.settingsView(c, p)
			})
			rule(c, p)
			ui.Column(c).Padding(inset).Children(func() { a.toolbarView(c, p) })
			return
		}
		now := time.Now()
		sessions := a.claudeNow(now)
		a.claudeLine(c, p, sessions)
		ui.Scroll(c).Grow(1).MinHeight(0).MaxHeight(420).Children(func() {
			if a.showClaude && len(sessions.waiting)+sessions.leftOpen > 0 {
				ui.Column(c).Padding(inset).Children(func() { a.claudeList(c, p, sessions, now) })
				rule(c, p)
			}
			// The list takes the keyboard from the quick-add field's arrows
			// (listKeys); out of Tab's way, and the selected row shows it.
			list := ui.Column(c.Key("tasks")).Padding(inset).Gap(12).Focusable().TabStop(false).FocusRing(false).Bind(&a.listHandle)
			a.dropSections = a.dropSections[:0]
			list.Children(func() {
				a.sectionsView(c, p, data, timer)
				if a.showHelp {
					a.helpView(c, p)
				}
			})
			a.dropTasks(list, p)
			a.listKeys(c, list, tasks)
		})
		rule(c, p)
		ui.Column(c).Padding(inset).Gap(6).Children(func() {
			a.statusView(c, p)
			a.quickAddView(c, p, tasks)
			a.toolbarView(c, p)
		})
	})
}

// headerHamster is the hamster in the panel's header, as the timer goes:
// focusing, doing what the break prompt suggests while a break is due or
// runs, and drinking water while nothing is timed.
func headerHamster(timer pomodoroSnapshot) (*ui.Bitmap, string) {
	switch timer.Phase {
	case phaseFocus, phasePaused:
		return hamsterFocus, locales.HamsterFocusing()
	case phaseBreakPending, phaseBreak:
		tip, hamster := breakAdvice(max(timer.StreakSeconds/60, timer.SessionFocusMinutes))
		return hamster, tip
	}
	return hamsterDrink, locales.HamsterIdle()
}

// hamsterSize is the hamster's box in the header: as tall as the header's
// two lines, so the header keeps one height in every timer state.
const hamsterSize = 48

func (a *app) headerView(c *ui.Context, p palette, data todo.Data, timer pomodoroSnapshot) {
	// The hamster is centered on the check circles' column below it.
	ui.Row(c).Padding(inset, edge, inset, iconAxis-hamsterSize/2).Gap(8).AlignItems(ui.Center).Children(func() {
		hamster, label := headerHamster(timer)
		ui.Image(c, hamster).Size(hamsterSize, hamsterSize).Fit(ui.Contain).Label(label).Tooltip(label)
		a.headerLines(c, p, data, timer)
	})
}

func (a *app) headerLines(c *ui.Context, p palette, data todo.Data, timer pomodoroSnapshot) {
	ui.Column(c).Grow(1).Gap(4).Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Baseline).Children(func() {
			ui.Text(c, locales.TierToday()).FontSize(textTitle).FontWeight(600).TextColor(p.Ink)
			ui.Text(c, headerDate(c.Locale(), data.TodayDate)).FontSize(textSmall).TextColor(p.Muted)
			ui.Spacer(c)
			_, done, total := todo.TodayCounts(data, a.activeTag)
			ui.Text(c, fmt.Sprintf("%d/%d", done, total)).Font(monoFont).FontSize(textSmall).TextColor(p.Muted)
		})
		// The controls are all one height: a header that changes height
		// resizes the panel, which macOS animates.
		ui.Row(c).FillWidth().Height(control).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Row(c).Gap(4).AlignItems(ui.Baseline).Tooltip(locales.FocusTotalTip()).Children(func() {
				ui.Text(c, locales.FocusTotal()).FontSize(textSmall).TextColor(p.Muted)
				ui.Text(c, formatFocus(a.todayFocusSeconds(timer))).Font(monoFont).FontSize(textSmall).TextColor(p.Muted)
			})
			if a.activeTag != "" {
				a.tagChip(c, p)
			}
			ui.Spacer(c)
			a.timerControl(c, p, timer)
		})
	})
}

// tagChip shows the tag the list is filtered by; a click clears it.
func (a *app) tagChip(c *ui.Context, p palette) {
	tag := a.activeTag
	b := ui.ButtonBase(c).Label(locales.ClearTagFilter(tag)).Tooltip(locales.ClearTagFilter(tag)).Height(control).Padding(0, 6, 0, 8).Radius(radius).Background(p.Selected)
	if b.Hovered() || b.Pressed() {
		b.Background(p.Selected.Alpha(1.8))
	}
	b.Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "#"+tag).FontSize(textSmall).FontWeight(500).TextColor(p.Ink)
			ui.Icon(c, icons.close).Size(10, 10).TextColor(p.Muted)
		})
	})
	if b.Clicked() {
		a.activeTag = ""
	}
}

// pill is how the timer's control looks: Ink while time is running or a
// break is due, a wash otherwise; fg and muted are its text's colors, and
// hover the fill of its buttons under the pointer.
type pill struct {
	fill, fg, muted, hover ui.Color
}

func timerPill(p palette, timer pomodoroSnapshot) pill {
	if timer.Phase == phaseFocus || timer.Phase == phaseBreakPending {
		return pill{fill: p.Ink, fg: p.Paper, muted: p.Paper.Alpha(0.72), hover: p.Paper.Alpha(0.16)}
	}
	return pill{fill: p.Hover, fg: p.Ink, muted: p.Muted, hover: p.Selected}
}

// button is a button inside the pill: 4 shorter than it, by inner =
// outer - padding.
func (s pill) button(c *ui.Context, label, tip string, content func(color ui.Color)) ui.Element {
	b := ui.ButtonBase(c).Label(label).Tooltip(tip).Height(control-4).MinWidth(control-4).Padding(0, 4).Radius(innerRadius)
	color := s.muted
	if b.Hovered() || b.Pressed() {
		color = s.fg
		b.Background(s.hover)
	}
	b.Children(func() { content(color) })
	return b
}

// timerControl is the timer at the header's right: its state and the
// buttons that change it, always in that place.
func (a *app) timerControl(c *ui.Context, p palette, timer pomodoroSnapshot) {
	s := timerPill(p, timer)
	ui.Row(c).Height(control).Padding(0, 2).Gap(0).AlignItems(ui.Center).Radius(radius).Background(s.fill).Children(func() {
		switch timer.Phase {
		case phaseIdle:
			// One click starts the length chosen last; the chevron
			// chooses another.
			minutes := timer.SelectedFocusMinutes
			start := s.button(c, locales.StartFocus(), locales.StartFocus()+" · "+locales.Minutes(minutes), func(color ui.Color) {
				ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
					glyph(c, "play.fill", icons.play, 10, color)
					ui.Text(c, strconv.Itoa(minutes)+"m").Font(monoFont).FontSize(textSmall).TextColor(color)
				})
			})
			if start.Clicked() {
				a.pomodoro.Start(minutes)
			}
			ui.Box(c).Width(1).Height(12).Background(p.Line)
			choose := s.button(c, locales.ChooseFocusLength(), locales.ChooseFocusLength(), func(color ui.Color) {
				glyph(c, "chevron.down", icons.chevron, 9, color)
			})
			choose.Menu(func(m *ui.Menu) {
				for _, preset := range focusPresets {
					if m.Item(locales.Minutes(preset)).Radio(preset == minutes).Chosen() {
						a.pomodoro.Start(preset)
					}
				}
			})
		case phaseFocus, phasePaused:
			ui.Row(c).Padding(0, 6, 0, 6).Gap(6).AlignItems(ui.Baseline).Children(func() {
				if timer.BoundTaskText != "" {
					ui.Text(c, truncateRunes(timer.BoundTaskText, 8)).MaxLines(1).Ellipsis("…").FontSize(textSmall).TextColor(s.muted)
				}
				time := ui.Text(c, timer.TimeString()).Font(monoFont).FontSize(textBody).FontWeight(600).TextColor(s.fg)
				if timer.Phase == phasePaused {
					time.TextColor(s.muted)
				}
			})
			if timer.Phase == phaseFocus {
				if s.button(c, locales.Pause(), locales.Pause(), func(color ui.Color) {
					glyph(c, "pause.fill", icons.pause, 10, color)
				}).Clicked() {
					a.pomodoro.Pause()
				}
			} else if s.button(c, locales.Resume(), locales.Resume(), func(color ui.Color) {
				glyph(c, "play.fill", icons.play, 10, color)
			}).Clicked() {
				a.pomodoro.Resume()
			}
			if s.button(c, locales.StopAndRecord(), locales.StopAndRecord(), func(color ui.Color) {
				glyph(c, "stop.fill", icons.stop, 10, color)
			}).Clicked() {
				a.pomodoro.Stop()
			}
		case phaseBreakPending:
			ui.Text(c, locales.BreakDue()).FontSize(textSmall).FontWeight(600).TextColor(s.fg).Padding(0, 4, 0, 6)
			if s.button(c, locales.StartBreak(), locales.StartBreak(), func(color ui.Color) {
				ui.Text(c, locales.Start()).FontSize(textSmall).TextColor(color).Underline()
			}).Clicked() {
				a.pomodoro.StartBreak()
			}
			if s.button(c, locales.SkipBreak(), locales.SkipBreak(), func(color ui.Color) {
				glyph(c, "arrow.right", icons.arrow, 11, color)
			}).Clicked() {
				a.pomodoro.Skip()
			}
		case phaseBreak:
			ui.Text(c, timer.TimeString()).Font(monoFont).FontSize(textBody).TextColor(s.fg).Padding(0, 4, 0, 6)
			if s.button(c, locales.SkipBreak(), locales.SkipBreak(), func(color ui.Color) {
				glyph(c, "arrow.right", icons.arrow, 11, color)
			}).Clicked() {
				a.pomodoro.Skip()
			}
		}
	})
}

func (a *app) sectionsView(c *ui.Context, p palette, data todo.Data, timer pomodoroSnapshot) {
	if a.activeTag == "" {
		if len(data.TodayItems) == 0 {
			empty := ui.Column(c.Key("empty-today"))
			empty.Children(func() {
				emptyState(c, p, locales.EmptyToday(), locales.EmptyTodayHint(keysFor(runtime.GOOS).enter))
			})
			a.noteDropSection(todo.Today, empty, empty)
		} else {
			a.sectionView(c, p, data, timer, todo.Today, "")
		}
		if len(data.ThreeDayItems) > 0 {
			a.sectionView(c, p, data, timer, todo.ThreeDay, tierName(todo.ThreeDay))
		}
		if len(data.WeekItems) > 0 {
			a.sectionView(c, p, data, timer, todo.Week, tierName(todo.Week))
		}
		return
	}
	matches := 0
	for _, tier := range []todo.Tier{todo.Today, todo.ThreeDay, todo.Week} {
		items := todo.FilteredItems(data, tier, a.activeTag)
		if len(items) == 0 {
			continue
		}
		a.sectionView(c, p, data, timer, tier, tierName(tier))
		matches += len(items)
	}
	if matches == 0 {
		emptyState(c, p, locales.EmptyFilter(), "")
	}
}

// sectionView is a tier's rows under its title, closer to them than to
// the section above.
func (a *app) sectionView(c *ui.Context, p palette, data todo.Data, timer pomodoroSnapshot, tier todo.Tier, title string) {
	section := ui.Column(c.Key(fmt.Sprintf("section-%d", tier))).Gap(4)
	section.Children(func() {
		if title != "" {
			sectionHeading(c, p, title).Padding(4, inset, 0, inset)
		}
		rows := ui.Column(c.Key("rows")).Gap(rowGap)
		a.noteDropSection(tier, section, rows)
		rows.Children(func() {
			for _, item := range todo.FilteredItems(data, tier, a.activeTag) {
				a.taskRow(c, p, item, tier, timer)
			}
		})
	})
}

// checkMark is a task's check circle: a ring while open, Ink under the
// pointer, and filled with a check once done; one size either way.
func checkMark(c *ui.Context, p palette, done, hovered bool) {
	const size = 14
	if done {
		ui.Box(c).Size(size, size).Radius(size / 2).Background(p.Faint).Center().Children(func() {
			ui.Icon(c, icons.check).Size(10, 10).TextColor(p.Paper)
		})
		return
	}
	ring := p.Faint
	if hovered {
		ring = p.Ink
	}
	ui.Box(c).Size(size, size).Radius(size/2).Border(1.5, ring)
}

func (a *app) taskRow(c *ui.Context, p palette, item todo.Item, tier todo.Tier, timer pomodoroSnapshot) {
	row := ui.Row(c.Key(fmt.Sprintf("task-%d-%d", tier, item.ID))).MinHeight(rowHeight).Gap(2).AlignItems(ui.Center).Padding(5, inset)
	selected := a.listFocused && a.selID == item.ID && a.selTier == tier
	if selected && a.selScroll {
		row.ScrollIntoView()
		a.selScroll = false
	}
	row = taskCard(row, p, row.Hovered(), selected)
	if !item.Done {
		a.noteDropRow(row, item.ID)
		if a.editingID != item.ID {
			row.Drag(taskDrag{item.ID, tier})
		}
		if row.Dragging() {
			// Dim in its place; the copy under the pointer is not, and has
			// a ground of its own over the rows it passes.
			row.Background(p.Surface).Opacity(0.3)
		}
	}
	row.Children(func() {
		mark := ui.Transparent
		if !item.Done {
			mark = quadrantColor(int(item.Quadrant), p)
		}
		ui.Box(c).Width(2).Height(16).Radius(1).Background(mark)
		check := ui.ButtonBase(c).Size(control, control).Label(locales.ToggleTask(item.Text)).Tooltip(locales.ToggleTaskTip()).Radius(innerRadius)
		check.Children(func() { checkMark(c, p, item.Done, check.Hovered()) })
		if check.Clicked() {
			a.perform(a.store.Toggle(item.ID, tier))
		}
		if a.editingID == item.ID && a.editingTier == tier {
			// A text area without a look, at the task text's size: it wraps
			// as the text did, so the row keeps its height and the text its
			// place. Enter saves rather than breaking the line.
			input := ui.TextAreaBase(c.Key("edit"), &a.editText).Grow(1).Lines(1, 12).FontSize(textTitle).TextColor(p.Ink).
				Bind(&a.editHandle).AutoFocus().Label(locales.EditTask()).
				OnTextKey(func(k ui.TextKey) bool {
					if k.Key != ui.KeyEnter {
						return false
					}
					a.editSubmit = true
					return true
				})
			ui.Box(c).Width(rowActionsWidth) // the actions' column, empty while editing
			if a.editSubmit {
				a.editSubmit = false
				a.finishEdit(c, true)
			} else if input.Shortcut(0, ui.KeyEscape) {
				a.finishEdit(c, false)
			} else if a.editingID == item.ID {
				focused := a.editHandle.Focused(c)
				if a.editStarting {
					a.editStarting = false
				} else if a.editFocused && !focused {
					a.finishEdit(c, true)
				}
				a.editFocused = focused
			}
			return
		}

		ui.Row(c).Grow(1).Gap(6).Wrap().AlignItems(ui.Baseline).Padding(0, 0, 0, 2).Children(func() {
			textColor := p.Ink
			if item.Done {
				textColor = p.Muted
			}
			text := ui.Text(c, item.Text).FontSize(textTitle).TextColor(textColor)
			if item.Done {
				text.Strikethrough()
			}
			for _, tag := range item.Tags {
				b := ui.ButtonBase(c).Label(locales.FilterTag(tag))
				b.Children(func() {
					t := ui.Text(c, "#"+tag).FontSize(textSmall).TextColor(p.Muted)
					if b.Hovered() {
						t.TextColor(p.Ink).Underline()
					}
				})
				if b.Clicked() {
					if a.activeTag == tag {
						a.activeTag = ""
					} else {
						a.activeTag = tag
					}
				}
			}
			if item.FocusMinutes > 0 {
				ui.Text(c, fmt.Sprintf("%dm", item.FocusMinutes)).Font(monoFont).FontSize(textSmall).TextColor(p.Muted)
			}
		})

		running := timer.Phase == phaseFocus || timer.Phase == phasePaused
		bound := running && timer.BoundTaskID == item.ID
		playLabel := locales.StartFocus()
		if running {
			playLabel = locales.TimeThisTask()
		}
		// Delete, then the most used action at the row's end: start the
		// task, or the mark of the task being timed, which stays.
		ui.Row(c).Width(rowActionsWidth).Gap(2).AlignItems(ui.Center).Justify(ui.End).Children(func() {
			active := (row.Hovered() || selected) && !row.Dragging()
			if active {
				if iconButton(c, "trash", icons.trash, locales.DeleteTask(), p).Clicked() {
					a.deleteTask(item.ID, tier)
				}
			}
			if bound {
				ui.Box(c).Size(control, control).Center().Label(locales.TimingThisTask()).Children(func() {
					glyph(c, "timer", icons.timer, 14, p.Ink)
				})
			} else if active {
				if iconButton(c, "play.fill", icons.play, playLabel, p).Disabled(item.Done).Clicked() {
					a.pomodoro.StartTask(item, tier, 0)
				}
			}
		})
	})
	if row.Clicked() && a.editingID == 0 {
		// A click on the list focuses it; select the row, so the keys that
		// follow act on it rather than on nothing.
		a.selectTask(c, taskRef{tier, item})
	}
	if row.DoubleClicked() {
		a.beginEdit(c, item, tier)
	}
	row.ContextMenu(func(m *ui.Menu) {
		if m.Item(locales.MenuEdit()).Chosen() {
			a.beginEdit(c, item, tier)
		}
		m.Submenu(locales.StartFocus(), func(sub *ui.Menu) {
			for _, minutes := range focusPresets {
				if sub.Item(locales.Minutes(minutes)).Disabled(item.Done).Chosen() {
					a.pomodoro.StartTask(item, tier, minutes)
				}
			}
		})
		m.Submenu(locales.MenuQuadrant(), func(sub *ui.Menu) {
			labels := []string{locales.Quadrant1(), locales.Quadrant2(), locales.Quadrant3(), locales.Quadrant4()}
			for i, label := range labels {
				quadrant := todo.Quadrant(i + 1)
				if sub.Item(label).Radio(item.Quadrant == quadrant).Chosen() {
					a.perform(a.store.SetQuadrant(item.ID, quadrant, tier))
				}
			}
			if sub.Item(locales.ClearQuadrant()).Chosen() {
				a.perform(a.store.SetQuadrant(item.ID, todo.QuadrantNone, tier))
			}
		})
		m.Submenu(locales.MenuMoveTo(), func(sub *ui.Menu) {
			for _, target := range []todo.Tier{todo.Today, todo.ThreeDay, todo.Week} {
				if target != tier && sub.Item(tierName(target)).Chosen() {
					a.perform(a.store.Move(item.ID, tier, target))
				}
			}
		})
		m.Separator()
		if m.Item(locales.MenuDelete()).Danger().Chosen() {
			a.deleteTask(item.ID, tier)
		}
	})
}

// rowActionsWidth holds a row's two action buttons.
const rowActionsWidth = 2*control + 2

// deleteTask deletes a task and offers to bring it back.
func (a *app) deleteTask(id uint64, tier todo.Tier) {
	deleted, err := a.store.Delete(id, tier)
	a.perform(err)
	if err != nil || deleted.Index < 0 {
		return
	}
	status := locales.StatusDeleted(truncateRunes(deleted.Item.Text, 14))
	a.undo = &undoDelete{deleted, status}
	a.setStatus(status)
}

// undoDeleteTask puts the task deleted last back where it was.
func (a *app) undoDeleteTask() {
	if a.undo == nil {
		return
	}
	a.perform(a.store.Restore(a.undo.deleted))
}

// undoDelete is the task deleted last, while the status line offers to
// bring it back: until the next change, or the panel closes.
type undoDelete struct {
	deleted todo.Deleted
	status  string
}

// emptyState says that a list is empty, and what to do about it.
func emptyState(c *ui.Context, p palette, text, hint string) {
	ui.Column(c).Padding(20, inset).Center().Gap(4).Children(func() {
		ui.Text(c, text).FontSize(textBody).TextColor(p.Muted)
		if hint != "" {
			ui.Text(c, hint).FontSize(textSmall).TextColor(p.Muted)
		}
	})
}

// taskRef is one task as the panel lists it.
type taskRef struct {
	tier todo.Tier
	item todo.Item
}

// visibleTasks lists the tasks the panel shows, in its order, which is the
// order the arrow keys move through.
func (a *app) visibleTasks(data todo.Data) []taskRef {
	var tasks []taskRef
	for _, tier := range []todo.Tier{todo.Today, todo.ThreeDay, todo.Week} {
		for _, item := range todo.FilteredItems(data, tier, a.activeTag) {
			tasks = append(tasks, taskRef{tier, item})
		}
	}
	return tasks
}

func (a *app) selectTask(c *ui.Context, t taskRef) {
	a.selTier, a.selID, a.selScroll = t.tier, t.item.ID, true
	a.listHandle.Focus(c)
}

func (a *app) clearSelection() { a.selID = 0 }

func (a *app) focusQuickAdd(c *ui.Context) {
	a.clearSelection()
	a.quickAddHandle.Focus(c)
}

// listKeys handles the keys of the focused task list: the arrows move the
// selection, and the other keys act on the selected task. The arrows of
// the quick-add field start it (quickAddView).
func (a *app) listKeys(c *ui.Context, list ui.Element, tasks []taskRef) {
	if a.editingID != 0 {
		return
	}
	if a.undo != nil && list.Shortcut(ui.Cmd, ui.KeyZ) {
		a.undoDeleteTask()
		return
	}
	if len(tasks) == 0 {
		return
	}
	i := slices.IndexFunc(tasks, func(t taskRef) bool { return t.tier == a.selTier && t.item.ID == a.selID })
	if i < 0 {
		// Nothing selected yet (a click focused the list), or the selected
		// task went away (an external edit).
		switch {
		case list.Shortcut(0, ui.KeyDown):
			a.selectTask(c, tasks[0])
		case list.Shortcut(0, ui.KeyUp):
			a.selectTask(c, tasks[len(tasks)-1])
		case list.Shortcut(0, ui.KeyEscape):
			a.focusQuickAdd(c)
		}
		return
	}
	t := tasks[i]
	switch {
	case list.Shortcut(ui.Cmd, ui.KeyUp):
		a.moveTask(t, -1)
	case list.Shortcut(ui.Cmd, ui.KeyDown):
		a.moveTask(t, 1)
	case list.Shortcut(0, ui.KeyUp):
		if i > 0 {
			a.selectTask(c, tasks[i-1])
		}
	case list.Shortcut(0, ui.KeyDown):
		if i+1 < len(tasks) {
			a.selectTask(c, tasks[i+1])
		} else {
			a.focusQuickAdd(c) // the field is below the list
		}
	case list.Shortcut(0, ui.KeyEscape):
		a.focusQuickAdd(c)
	case list.Shortcut(0, ui.KeySpace):
		a.perform(a.store.Toggle(t.item.ID, t.tier))
		a.selScroll = true // done tasks sort last; the selection follows
	case list.Shortcut(0, ui.KeyEnter):
		a.beginEdit(c, t.item, t.tier)
	case list.Shortcut(0, ui.KeyF):
		if !t.item.Done {
			a.pomodoro.StartTask(t.item, t.tier, 0)
		}
	case list.Shortcut(ui.Cmd, ui.KeyBackspace):
		a.deleteTask(t.item.ID, t.tier)
		rest := slices.Delete(slices.Clone(tasks), i, i+1)
		if len(rest) == 0 {
			a.focusQuickAdd(c)
		} else {
			a.selectTask(c, rest[min(i, len(rest)-1)])
		}
	default:
		for q, key := range []ui.Key{ui.Key0, ui.Key1, ui.Key2, ui.Key3, ui.Key4} {
			if list.Shortcut(0, key) {
				a.perform(a.store.SetQuadrant(t.item.ID, todo.Quadrant(q), t.tier))
				a.selScroll = true
			}
		}
	}
}

// moveTask moves a task to the section above (step -1) or below (step 1),
// in the order the panel shows them. The selection goes with it.
func (a *app) moveTask(t taskRef, step int) {
	tiers := []todo.Tier{todo.Today, todo.ThreeDay, todo.Week}
	j := slices.Index(tiers, t.tier) + step
	if j < 0 || j >= len(tiers) {
		return
	}
	a.perform(a.store.Move(t.item.ID, t.tier, tiers[j]))
	a.selTier, a.selScroll = tiers[j], true
}

// statusView is the line of what went wrong or what was just done, over
// the quick-add field; after a delete it offers to undo it.
func (a *app) statusView(c *ui.Context, p palette) {
	status := a.statusText()
	if status == "" {
		return
	}
	ui.Row(c).MinHeight(28).Padding(4, 2, 4, inset).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, status).Grow(1).FontSize(textSmall).TextColor(p.Muted).MaxLines(2).Ellipsis("…")
		if a.undo != nil && a.undo.status == status {
			if textButton(c, "", nil, locales.Undo(), locales.Undo(), p).Clicked() {
				a.undoDeleteTask()
			}
		}
	})
}

func (a *app) quickAddView(c *ui.Context, p palette, tasks []taskRef) {
	// A field that reads as the next task row: the plus on the check
	// circles' column, the text where the tasks' text starts.
	field := ui.Row(c).Height(rowHeight).Padding(0, inset, 0, iconAxis-control/2-inset).Gap(2).AlignItems(ui.Center).Radius(radius).Background(p.Hover)
	field.Children(func() {
		ui.Box(c).Size(control, control).Center().Children(func() {
			glyph(c, "plus", icons.plus, 14, p.Faint)
		})
		placeholder := locales.QuickAddPlaceholder()
		if a.activeTag != "" {
			placeholder = locales.QuickAddTagPlaceholder(a.activeTag)
		}
		input := ui.TextInput(c.Key("quick-add"), &a.quickAdd).Grow(1).Bind(&a.quickAddHandle).Label(locales.QuickAdd()).Placeholder(placeholder).
			Background(ui.Transparent).Border(0, ui.Transparent).Radius(0).FontSize(textTitle).Padding(6, 0, 6, 2)
		switch {
		case input.Shortcut(0, ui.KeyUp) && len(tasks) > 0:
			a.selectTask(c, tasks[len(tasks)-1]) // the list is above the field
		case input.Shortcut(0, ui.KeyDown) && len(tasks) > 0:
			a.selectTask(c, tasks[0])
		case input.Shortcut(ui.Alt, ui.KeyEnter):
			a.submitQuickAdd(c, todo.ThreeDay)
		case input.Shortcut(ui.Cmd, ui.KeyEnter):
			a.submitQuickAdd(c, todo.Week)
		case input.Submitted():
			a.submitQuickAdd(c, todo.Today)
		}
		if iconButton(c, "arrow.right", icons.arrow, locales.AddToToday(), p).Disabled(strings.TrimSpace(a.quickAdd) == "").Clicked() {
			a.submitQuickAdd(c, todo.Today)
		}
	})
}

func (a *app) submitQuickAdd(c *ui.Context, tier todo.Tier) {
	if strings.TrimSpace(a.quickAdd) == "" {
		return
	}
	raw := a.quickAdd
	if a.activeTag != "" {
		raw += " #" + a.activeTag
	}
	if err := a.store.Add(raw, tier); err != nil {
		a.perform(err)
		return
	}
	a.quickAdd = ""
	a.perform(nil)
	a.quickAddHandle.Focus(c)
}

// toolbarView is the panel's last line. Its buttons' fills reach past the
// edge, so their icons and text keep it.
func (a *app) toolbarView(c *ui.Context, p palette) {
	ui.Row(c).Height(control).Padding(0, edge-inset-6).Gap(2).AlignItems(ui.Center).Children(func() {
		open := textButton(c, "doc.text", icons.file, "todos.md", locales.OpenFile(), p)
		if open.Clicked() {
			a.openTodoFile()
		}
		open.ContextMenu(func(m *ui.Menu) {
			if m.Item(locales.ShowInFolder()).Chosen() {
				mygo.Shell.ShowItemInFolder(a.store.Path())
			}
			if m.Item(locales.CopyPath()).Chosen() {
				mygo.Clipboard.WriteText(a.store.Path())
			}
		})
		ui.Spacer(c)
		if iconButton(c, "slider.horizontal.3", icons.sliders, locales.Settings(), p).Clicked() {
			a.showSettings = !a.showSettings
			if a.showSettings && loginSwitch {
				// As the system has it: Task Manager can turn it off.
				a.openAtLogin = mygo.App.OpenAtLogin()
			}
		}
		if iconButton(c, "questionmark.circle", icons.help, locales.Help(), p).Clicked() {
			a.showHelp = !a.showHelp
			a.showSettings = false
		}
		if textButton(c, "power", icons.quit, locales.Quit(), locales.QuitHibi(), p).Clicked() {
			mygo.App.Quit()
		}
	})
}

func (a *app) helpView(c *ui.Context, p palette) {
	ui.Column(c).Padding(4, inset, 4, inset).Gap(8).Children(func() {
		sectionHeading(c, p, locales.HelpTitle())
		keys := keysFor(runtime.GOOS)
		home, _ := os.UserHomeDir()
		var lines []string
		if a.hotkey != "" {
			lines = append(lines, locales.Help1(hotkeyLabel(a.hotkey, runtime.GOOS)))
		}
		lines = append(lines,
			locales.Help2(keys.enter, keys.altEnter, keys.cmdEnter), locales.Help3(keys.enter, keys.cmdDelete),
			locales.Help4(keys.cmdArrows), locales.Help5(), locales.Help6(), locales.Help7(), locales.Help8(),
			locales.Help9(), locales.Help10(displayPath(a.store.Path(), home, runtime.GOOS)))
		for _, line := range lines {
			ui.Text(c, line).FontSize(textSmall).TextColor(p.Muted)
		}
	})
}

// settingsView replaces the task list while the settings are open. Each
// change applies and saves at once. Groups are 16 apart, split by a rule;
// the settings in a group are 12 apart.
func (a *app) settingsView(c *ui.Context, p palette) {
	group := func(heading string, children func()) {
		ui.Column(c).Gap(12).Children(func() {
			if heading != "" {
				sectionHeading(c, p, heading)
			}
			children()
		})
	}
	ui.Column(c).Padding(12, edge, edge, edge).Gap(16).Children(func() {
		ui.Row(c).FillWidth().Height(control).AlignItems(ui.Center).Children(func() {
			ui.Text(c, locales.Settings()).FontSize(textTitle).FontWeight(600).TextColor(p.Ink)
			ui.Spacer(c)
			// Its icon, not its fill, on the edge, as the switches below.
			if iconButton(c, "xmark", icons.close, locales.CloseSettings(), p).MarginEnd(-5).Clicked() {
				a.showSettings = false
			}
		})
		changed := false
		group(locales.AutoSenseHeading(), func() {
			settingRow(c, p, locales.AutoStartTitle(), locales.AutoStartNote(breakMinutes),
				func() {
					changed = ui.Switch(c, &a.autoSense.AutoStart).Label(locales.AutoStartTitle()).Changed() || changed
				})
			settingRow(c, p, locales.EndOnAwayTitle(), locales.EndOnAwayNote(),
				func() {
					changed = ui.Switch(c, &a.autoSense.EndOnAway).Label(locales.EndOnAwayTitle()).Changed() || changed
				})
			watchingAway := a.autoSense.watchesAway()
			note := locales.AwayNote()
			if a.autoSense.ActivityAware {
				note = locales.AwayNoteActivity()
			}
			if !watchingAway {
				note = locales.AwayNoteUnused()
			}
			choiceRow(c, p, locales.AwayLabel(), note, func() {
				if ui.Segmented(c, &a.awayIndex, minuteLabels(awayPresets)...).Label(locales.AwayLabel()).Disabled(!watchingAway).Changed() {
					a.autoSense.AwayMinutes = awayPresets[a.awayIndex]
					changed = true
				}
			})
		})
		rule(c, p)
		group("", func() {
			settingRow(c, p, locales.SitSettingTitle(), locales.SitSettingNote(),
				func() {
					changed = ui.Switch(c, &a.autoSense.SitReminder).Label(locales.SitSettingTitle()).Changed() || changed
				})
			choiceRow(c, p, locales.SitLabel(), locales.SitStudy(), func() {
				if ui.Segmented(c, &a.sitIndex, minuteLabels(sitPresets)...).Label(locales.SitLabel()).Disabled(!a.autoSense.SitReminder).Changed() {
					a.autoSense.SitMinutes = sitPresets[a.sitIndex]
					changed = true
				}
			})
		})
		if activitySupported {
			rule(c, p)
			settingRow(c, p, locales.ActivityTitle(), locales.ActivityNote(),
				func() {
					changed = ui.Switch(c, &a.autoSense.ActivityAware).Label(locales.ActivityTitle()).Changed() || changed
				})
		}
		if !a.autoSense.watches() && !a.autoSense.ActivityAware {
			ui.Text(c, locales.AllOffNote()).FontSize(textSmall).TextColor(p.Muted)
		}
		if changed {
			a.setAutoSense(a.autoSense)
		}
		rule(c, p)
		ui.Column(c).Gap(6).Children(func() {
			ui.Text(c, locales.NoteTitle()).FontSize(textBody).TextColor(p.Ink)
			if ui.TextInput(c.Key("reminder-note"), &a.noteText).FillWidth().MaxLength(noteMaxLength).Label(locales.NoteTitle()).Placeholder(locales.NotePlaceholder()).
				Background(p.Hover).Border(0, ui.Transparent).Radius(radius).FontSize(textBody).Padding(6, inset).Changed() {
				a.saveNote()
			}
			ui.Text(c, locales.NoteNote()).FontSize(textSmall).TextColor(p.Muted)
		})
		if loginSwitch {
			rule(c, p)
			group(locales.StartupHeading(), func() {
				settingRow(c, p, locales.OpenAtLoginTitle(), locales.OpenAtLoginNote(),
					func() {
						if ui.Switch(c, &a.openAtLogin).Label(locales.OpenAtLoginTitle()).Changed() {
							a.setOpenAtLogin(a.openAtLogin)
						}
					})
			})
		}
		rule(c, p)
		group(locales.LanguageHeading(), func() {
			langs := mygo.App.Languages()
			names := make([]string, len(langs))
			for i, tag := range langs {
				names[i] = i18n.Autonym(tag)
			}
			shown := slices.Index(langs, c.Locale())
			ui.Row(c).Children(func() {
				if ui.Segmented(c, &shown, names...).Label(locales.LanguageHeading()).Changed() {
					mygo.App.SetLocale(langs[shown]) // kept for the next launches
				}
			})
		})
	})
}

func minuteLabels(presets []int) []string {
	labels := make([]string, len(presets))
	for i, minutes := range presets {
		labels[i] = strconv.Itoa(minutes)
	}
	return labels
}

// settingRow is a setting's title and switch on one line, its note below.
func settingRow(c *ui.Context, p palette, title, note string, control func()) {
	ui.Column(c).Gap(4).Children(func() {
		ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Text(c, title).FontSize(textBody).TextColor(p.Ink).Grow(1)
			control()
		})
		ui.Text(c, note).FontSize(textSmall).TextColor(p.Muted)
	})
}

// choiceRow is a setting's title over its choices, its note below.
func choiceRow(c *ui.Context, p palette, title, note string, choices func()) {
	ui.Column(c).Gap(6).Children(func() {
		ui.Text(c, title).FontSize(textBody).TextColor(p.Ink)
		ui.Row(c).Children(choices) // the track only as wide as its segments
		ui.Text(c, note).FontSize(textSmall).TextColor(p.Muted)
	})
}

func (a *app) beginEdit(c *ui.Context, item todo.Item, tier todo.Tier) {
	if a.editingID != 0 && (a.editingID != item.ID || a.editingTier != tier) {
		a.finishEdit(c, true)
	}
	a.editingID, a.editingTier = item.ID, tier
	a.editText = item.EditableText()
	a.editFocused = false
	a.editStarting = true
	a.editSubmit = false
	a.editingActive.Store(true)
}

func (a *app) finishEdit(c *ui.Context, save bool) {
	if a.editingID == 0 {
		return
	}
	// A task is one line in todos.md: a pasted line break becomes a space.
	id, tier, raw := a.editingID, a.editingTier, strings.Join(strings.Fields(strings.ReplaceAll(a.editText, "\n", " ")), " ")
	a.editingID = 0
	a.editFocused = false
	a.editingActive.Store(false)
	if save {
		changed, err := a.store.UpdateText(id, raw, tier)
		if err != nil {
			a.perform(err)
		} else if !changed {
			a.setStatus(locales.StatusEmptyTextKept())
		}
	}
	if a.reloadPending.Swap(false) {
		a.reloadFromDisk()
	}
	if a.selID != 0 {
		a.listHandle.Focus(c) // back to the list the edit started from
	}
}

// promptBackground is the break prompt window's color before its first
// frame: the palette's paper, light and dark.
const promptBackground = "light-dark(#F9F9F9, #2C2C2E)"

const promptWidth = 320

// noteMaxLength keeps the user's own line in the reminders to two lines of
// the break prompt.
const noteMaxLength = 40

// promptHeight is the break prompt's height: taller with the user's note.
func promptHeight(note string) int {
	if note == "" {
		return 280
	}
	return 324
}

func (a *app) breakPromptView(c *ui.Context) {
	p := applyPalette(c)
	timer := a.pomodoro.Snapshot()
	streak := timer.StreakSeconds / 60
	tip, hamster := breakAdvice(max(streak, timer.SessionFocusMinutes))
	ui.Column(c).Fill().Padding(16, 20).Background(p.Paper).Children(func() {
		ui.Column(c).Grow(1).Center().Justify(ui.Center).Gap(4).Children(func() {
			ui.Image(c, hamster).Size(56, 56).Fit(ui.Contain)
			ui.Text(c, locales.PromptTitle()).FontSize(16).FontWeight(600).TextColor(p.Ink).Padding(4, 0, 0, 0)
			ui.Text(c, locales.PromptDone(timer.SessionFocusMinutes)).FontSize(textBody).TextColor(p.Muted)
			// A break skipped since the last rest: say how long it has been.
			if streak > timer.SessionFocusMinutes {
				ui.Text(c, locales.PromptStreak(streak)).FontSize(textBody).FontWeight(600).TextColor(p.Ink).TextAlign(ui.Center)
			}
			ui.Text(c, tip).FontSize(textTitle).TextColor(p.Ink).TextAlign(ui.Center).Padding(8, 0, 0, 0)
			if note := a.reminderNote(); note != "" {
				ui.Text(c, note).FontSize(textTitle).FontWeight(600).TextColor(p.Ink).TextAlign(ui.Center).MaxLines(2).Ellipsis("…")
			}
			ui.Text(c, locales.PromptRest(breakMinutes)).FontSize(textSmall).TextColor(p.Muted)
		})
		// The main action last, filled; skipping beside it, quieter.
		ui.Row(c).FillWidth().Gap(8).Padding(12, 0, 0, 0).Children(func() {
			if secondaryButton(c, locales.Skip(), p).Grow(1).Basis(0).Tooltip(locales.SkipBreak()).Clicked() {
				a.pomodoro.Skip()
			}
			if primaryButton(c, locales.StartBreak(), p).Grow(1).Basis(0).Clicked() {
				a.pomodoro.StartBreak()
			}
		})
	})
}

// breakAdvice suggests what to do in the break after minutes of focus in
// a row, and the hamster that shows it: the longer the user sat, the more
// the body needs.
func breakAdvice(minutes int) (string, *ui.Bitmap) {
	switch {
	case minutes < 45:
		return locales.TipShort(), hamsterDrink
	case minutes < 90:
		return locales.TipMedium(), hamsterEyes
	case minutes < 150:
		return locales.TipLong(), hamsterStretch
	}
	return locales.TipVeryLong(), hamsterStretch
}

// tierName is a tier's name as the panel shows it.
func tierName(t todo.Tier) string {
	switch t {
	case todo.ThreeDay:
		return locales.TierThreeDay()
	case todo.Week:
		return locales.TierWeek()
	}
	return locales.TierToday()
}

// headerDate is today's date in the header, as "Fri, Nov 27" or
// "11月27日周五", in locale.
func headerDate(locale, date string) string {
	day, err := time.ParseInLocation("2006-01-02", date, time.Local)
	if err != nil {
		return date
	}
	return i18n.FormatDate(locale, day, i18n.DateOptions{Skeleton: "MMMEd"})
}

func truncateRunes(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit]) + "…"
}
