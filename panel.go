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
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// panelState is what the panel shows and what the user has going in it. The
// view reads it and is made once; a change of a signal changes only what
// shows it. Main thread only.
type panelState struct {
	// What the panel shows of the app, as sync last read it.
	data   *ui.Signal[todo.Data]
	timer  *ui.Signal[pomodoroSnapshot]
	focus  *ui.Signal[string] // today's focus, as formatFocus says it
	status *ui.Signal[string]
	claude *ui.Signal[claudeView]

	quickAdd *ui.Signal[string]
	// tag filters the list, "" for all of it.
	tag          *ui.Signal[string]
	showHelp     *ui.Signal[bool]
	showSettings *ui.Signal[bool]
	showClaude   *ui.Signal[bool]
	// selected is the task the keyboard's selection is on, 0 for none;
	// reveal counts the times it asked to be scrolled into view.
	selected *ui.Signal[uint64]
	reveal   *ui.Signal[int]
	// editing is the task edited in place, 0 for none, and editText its text.
	editing  *ui.Signal[uint64]
	editText *ui.Signal[string]
	// undo is the task deleted last, while the status line offers to bring
	// it back: until the next change, or the panel closes.
	undo *ui.Signal[*undoDelete]
	// drop is where the task dragged over the list would go.
	drop *ui.Signal[dropMark]

	list, field ui.Element
	// places are the elements of the list's entries, which a dragged task
	// goes between.
	places map[entryKey]ui.Element
}

func newPanelState() *panelState {
	return &panelState{
		data:         ui.NewSignalFunc(todo.Data{}, todo.Data.Same),
		timer:        ui.NewSignal(pomodoroSnapshot{}),
		focus:        ui.NewSignal(""),
		status:       ui.NewSignal(""),
		claude:       ui.NewSignalFunc(claudeView{}, claudeView.equal),
		quickAdd:     ui.NewSignal(""),
		tag:          ui.NewSignal(""),
		showHelp:     ui.NewSignal(false),
		showSettings: ui.NewSignal(false),
		showClaude:   ui.NewSignal(false),
		selected:     ui.NewSignal(uint64(0)),
		reveal:       ui.NewSignal(0),
		editing:      ui.NewSignal(uint64(0)),
		editText:     ui.NewSignal(""),
		undo:         ui.NewSignal((*undoDelete)(nil)),
		drop:         ui.NewSignal(dropMark{}),
		places:       map[entryKey]ui.Element{},
	}
}

// sync brings what the panel shows up to date with the store, the timer and
// the Claude Code sessions. Main thread only.
func (a *app) sync() {
	timer := a.pomodoro.Snapshot()
	a.view.data.Set(a.store.Snapshot())
	a.view.timer.Set(timer)
	a.view.focus.Set(formatFocus(a.todayFocusSeconds(timer)))
	a.view.status.Set(a.statusText())
	a.view.claude.Set(a.claudeNow(time.Now()))
}

// syncSoon has the panel sync on the main thread, while it shows. Any
// goroutine may call it.
func (a *app) syncSoon() {
	if post := a.panelPost.Load(); post != nil && a.panelShown.Load() {
		(*post)(a.sync)
	}
}

// The panel lines up on three columns. Its section headings, quadrant
// marks, status and toolbar start at edge. The hamster, the check circles
// and the quick-add plus are centered on iconAxis. Task text and the
// quick-add text start 2 past the check's box, at 48. A row is inset in
// the list and has inset of padding; the quadrant mark (2 wide) and the
// check's box follow 2 apart.
const iconAxis = inset + inset + 2 + 2 + control/2

// scrolls is a part of the panel that scrolls once it is higher than max.
func scrolls(max float32) s.Attr { return s.Of(s.Grow(1), s.MinHeight(0), s.MaxHeight(max)) }

var (
	listScroll     = scrolls(420)
	settingsScroll = scrolls(560) // taller than the panel may grow
	footer         = s.Of(s.Padding(inset), s.Gap(6), s.NoShrink(true))
)

func (a *app) panelView() {
	c := ui.Current()
	post := c.Post
	a.panelPost.Store(&post)
	applyTheme()
	vibrant := c.Vibrancy()
	c.Root().Style(s.Background(func() s.Color { return paperColor(vibrant.Get()) }))
	ui.Column().Style(s.Width(panelWidth), s.Height(s.Fill)).Children(func() {
		a.headerView()
		rule()
		ui.Show(a.view.showSettings, func() {
			ui.ScrollView().Style(settingsScroll).Children(a.settingsView)
			rule()
			ui.Column().Style(footer).Children(a.toolbarView)
		}, func() {
			a.claudeLine()
			ui.ScrollView().Style(listScroll).Children(func() {
				a.claudeList()
				a.listView()
				ui.Show(a.view.showHelp, a.helpView)
			})
			rule()
			ui.Column().Style(footer).Children(func() {
				a.statusView()
				a.quickAddView()
				a.toolbarView()
			})
		})
	})
}

// hamsterSays is a drawing of the hamster and what it says.
type hamsterSays struct {
	picture *ui.Bitmap
	says    string
}

// headerHamster is the hamster in the panel's header, as the timer goes:
// focusing, doing what the break prompt suggests while a break is due or
// runs, and drinking water while nothing is timed.
func headerHamster(timer pomodoroSnapshot) hamsterSays {
	switch timer.Phase {
	case phaseFocus, phasePaused:
		return hamsterSays{hamsterFocus, locales.HamsterFocusing()}
	case phaseBreakPending, phaseBreak:
		tip, hamster := breakAdvice(max(timer.StreakSeconds/60, timer.SessionFocusMinutes))
		return hamsterSays{hamster, tip}
	}
	return hamsterSays{hamsterDrink, locales.HamsterIdle()}
}

// hamsterSize is the hamster's box in the header: as tall as the header's
// two lines, so the header keeps one height in every timer state.
const hamsterSize = 48

var (
	// The hamster is centered on the check circles' column below it.
	headerRow = s.Of(s.Padding(inset, edge, inset, iconAxis-hamsterSize/2), s.Gap(8), s.Align(s.Center), s.NoShrink(true))
	titleLine = s.Of(s.Width(s.Fill), s.Gap(8), s.Align(s.Baseline))
	// The controls are all one height: a header that changes height
	// resizes the panel, which macOS animates.
	timerLine = s.Of(s.Width(s.Fill), s.Height(control), s.Gap(8), s.Align(s.Center))
)

func (a *app) headerView() {
	c, v := ui.Current(), a.view
	ui.Row().Style(headerRow).Children(func() {
		hamster := ui.NewMemo(func() hamsterSays { return headerHamster(v.timer.Get()) })
		says := func() string { return hamster.Get().says }
		ui.Image(func() ui.ImageSource { return hamster.Get().picture }).Fit(ui.Contain).
			ContentTransition(ui.ContentTransition{}).
			Label(says).Tooltip(says).Style(s.Width(hamsterSize), s.Height(hamsterSize), s.NoShrink(true))
		ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
			ui.Row().Style(titleLine).Children(func() {
				ui.Text(locales.TierToday).Style(strongTitle)
				ui.Text(func() string { return headerDate(c.Locale(), v.data.Get().TodayDate) }).Style(note)
				ui.Spacer()
				ui.Text(func() string {
					_, done, total := todo.TodayCounts(v.data.Get(), v.tag.Get())
					return fmt.Sprintf("%d/%d", done, total)
				}).Style(monoNote)
			})
			ui.Row().Style(timerLine).Children(func() {
				ui.Row().Style(s.Gap(4), s.Align(s.Baseline)).Tooltip(locales.FocusTotalTip).Children(func() {
					ui.Text(locales.FocusTotal).Style(note)
					ui.Text(v.focus).Style(monoNote)
				})
				ui.Show(func() bool { return v.tag.Get() != "" }, a.tagChip)
				ui.Spacer()
				a.timerControl()
			})
		})
	})
}

var chip = s.Of(s.Height(control), s.Padding(0, 6, 0, 8), s.Gap(6), s.Radius(radius), s.Background(pal.Selected), quick,
	s.Hover(s.Background(pal.Selected.Alpha(1.8))), s.Pressed(s.Background(pal.Selected.Alpha(1.8))))

// tagChip shows the tag the list is filtered by; a click clears it.
func (a *app) tagChip() {
	clear := func() string { return locales.ClearTagFilter(a.view.tag.Get()) }
	ui.ButtonBase().Label(clear).Tooltip(clear).OnClick(func() { a.view.tag.Set("") }).Style(chip).Children(func() {
		ui.Text(func() string { return "#" + a.view.tag.Get() }).Style(s.FontSize(textSmall), s.FontWeight(s.Medium), s.TextColor(pal.Ink))
		ui.Icon(icons.close).Style(s.Width(10), s.Height(10), s.TextColor(pal.Muted))
	})
}

// pill is how the timer's control looks: Ink while time is running or a
// break is due, a wash otherwise; fg and muted are its text's colors, and
// hover the fill of its buttons under the pointer.
type pill struct {
	fill, fg, muted, hover s.Color
	// button is the look of a button inside it: 4 shorter than the pill, by
	// inner = outer - padding.
	button s.Attr
}

func newPill(fill, fg, muted, hover s.Color) pill {
	return pill{fill: fill, fg: fg, muted: muted, hover: hover, button: s.Of(
		s.Height(control-4), s.MinWidth(control-4), s.Padding(0, 4), s.Gap(4), s.Radius(innerRadius), s.FontSize(textSmall), s.TextColor(muted), quick,
		s.Hover(s.Background(hover), s.TextColor(fg)), s.Pressed(s.Background(hover), s.TextColor(fg)),
	)}
}

var (
	darkPill = newPill(pal.Ink, pal.Paper, pal.Paper.Alpha(0.72), pal.Paper.Alpha(0.16))
	washPill = newPill(pal.Hover, pal.Ink, pal.Muted, pal.Selected)
)

func timerPill(phase pomodoroPhase) pill {
	if phase == phaseFocus || phase == phaseBreakPending {
		return darkPill
	}
	return washPill
}

// timerButton is a button inside the timer's control.
func (a *app) timerButton(label, tip func() string, content func(color func() s.Color)) ui.Element {
	hovered := ui.NewSignal(false)
	dark := func() bool { return timerPill(a.view.timer.Get().Phase).fill == darkPill.fill }
	return ui.ButtonBase().Label(label).Tooltip(tip).OnHover(hovered.Set).
		Style(washPill.button, s.When(dark, darkPill.button)).
		Children(func() {
			content(func() s.Color {
				p := timerPill(a.view.timer.Get().Phase)
				if hovered.Get() {
					return p.fg
				}
				return p.muted
			})
		})
}

// timerIcon is a timerButton of an icon.
func (a *app) timerIcon(name string, icon *ui.SVG, size float32, label func() string, do func()) {
	a.timerButton(label, label, func(color func() s.Color) { glyph(name, icon, size, color) }).OnClick(do)
}

// timerFace is what the timer's control holds: one face for a focus that
// runs and one that is paused, so that the button that switches the two
// keeps the keyboard's focus.
type timerFace int

const (
	faceIdle timerFace = iota
	faceFocus
	faceBreakDue
	faceBreak
)

func faceOf(phase pomodoroPhase) timerFace {
	switch phase {
	case phaseFocus, phasePaused:
		return faceFocus
	case phaseBreakPending:
		return faceBreakDue
	case phaseBreak:
		return faceBreak
	}
	return faceIdle
}

// timerControl is the timer at the header's right: its state and the
// buttons that change it, always in that place.
func (a *app) timerControl() {
	timer := a.view.timer
	phase := ui.NewMemo(func() pomodoroPhase { return timer.Get().Phase })
	face := ui.NewMemo(func() timerFace { return faceOf(phase.Get()) })
	left := ui.NewMemo(func() string { return timer.Get().TimeString() })
	ui.Row().Style(s.Height(control), s.Padding(0, 2), s.Align(s.Center), s.NoShrink(true), s.Radius(radius), quick,
		s.Background(func() s.Color { return timerPill(phase.Get()).fill })).Children(func() {
		ui.DynamicOn(face.Get, func(face timerFace) {
			switch face {
			case faceIdle:
				a.startControl()
			case faceFocus:
				paused := func() bool { return phase.Get() == phasePaused }
				bound := ui.NewMemo(func() string { return timer.Get().BoundTaskText })
				ui.Row().Style(s.Padding(0, 6), s.Gap(6), s.Align(s.Baseline)).Children(func() {
					ui.Show(func() bool { return bound.Get() != "" }, func() {
						ui.Text(func() string { return truncateRunes(bound.Get(), 8) }).
							Style(oneLine, s.FontSize(textSmall), s.TextColor(func() s.Color { return timerPill(phase.Get()).muted }))
					})
					ui.Text(left).Style(s.Font(monoFont), s.FontSize(textBody), s.FontWeight(s.Semibold),
						s.TextColor(func() s.Color {
							if paused() {
								return washPill.muted
							}
							return darkPill.fg
						}))
				})
				toggle := func() string {
					if paused() {
						return locales.Resume()
					}
					return locales.Pause()
				}
				a.timerButton(toggle, toggle, func(color func() s.Color) {
					ui.Show(paused, func() { glyph("play.fill", icons.play, 10, color) },
						func() { glyph("pause.fill", icons.pause, 10, color) })
				}).OnClick(func() {
					if a.pomodoro.Snapshot().Phase == phasePaused {
						a.pomodoro.Resume()
					} else {
						a.pomodoro.Pause()
					}
				})
				a.timerIcon("stop.fill", icons.stop, 10, locales.StopAndRecord, a.pomodoro.Stop)
			case faceBreakDue:
				ui.Text(locales.BreakDue).Style(s.FontSize(textSmall), s.FontWeight(s.Semibold), s.TextColor(darkPill.fg), s.Padding(0, 4, 0, 6))
				a.timerButton(locales.StartBreak, locales.StartBreak, func(func() s.Color) {
					ui.Text(locales.Start).Style(s.Underline(true))
				}).OnClick(a.pomodoro.StartBreak)
				a.timerIcon("arrow.right", icons.arrow, 11, locales.SkipBreak, a.pomodoro.Skip)
			case faceBreak:
				ui.Text(left).Style(s.Font(monoFont), s.FontSize(textBody), s.TextColor(washPill.fg), s.Padding(0, 4, 0, 6))
				a.timerIcon("arrow.right", icons.arrow, 11, locales.SkipBreak, a.pomodoro.Skip)
			}
		})
	})
}

// startControl starts the length chosen last in one click; its chevron
// chooses another.
func (a *app) startControl() {
	timer := a.view.timer
	minutes := func() int { return timer.Get().SelectedFocusMinutes }
	a.timerButton(locales.StartFocus,
		func() string { return locales.StartFocus() + " · " + locales.Minutes(minutes()) },
		func(color func() s.Color) {
			glyph("play.fill", icons.play, 10, color)
			ui.Text(func() string { return strconv.Itoa(minutes()) + "m" }).Style(s.Font(monoFont))
		}).OnClick(func() { a.pomodoro.Start(minutes()) })
	ui.Box().Style(s.Width(1), s.Height(12), s.Background(pal.Line))
	a.timerButton(locales.ChooseFocusLength, locales.ChooseFocusLength, func(color func() s.Color) {
		glyph("chevron.down", icons.chevron, 9, color)
	}).Menu(func(m *ui.Menu) {
		for _, preset := range focusPresets {
			m.Item(locales.Minutes(preset)).Radio(preset == timer.Peek().SelectedFocusMinutes).OnClick(func() { a.pomodoro.Start(preset) })
		}
	})
}

// statusView is the line of what went wrong or what was just done, over
// the quick-add field; after a delete it offers to undo it.
func (a *app) statusView() {
	v := a.view
	ui.Show(func() bool { return v.status.Get() != "" }, func() {
		ui.Row().Style(s.MinHeight(28), s.Padding(4, 2, 4, inset), s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Text(v.status).Style(note, s.Grow(1), s.Shrink(1), s.MinWidth(0), s.MaxLines(2))
			ui.Show(func() bool { u := v.undo.Get(); return u != nil && u.status == v.status.Get() }, func() {
				textButton("", nil, locales.Undo, locales.Undo).OnClick(a.undoDeleteTask)
			})
		})
	})
}

var (
	// quickField reads as the next task row: the plus on the check circles'
	// column, the text where the tasks' text starts.
	quickField = s.Of(s.Height(rowHeight), s.Padding(0, inset, 0, iconAxis-control/2-inset), s.Gap(2), s.Align(s.Center),
		s.Radius(radius), s.Background(pal.Hover))
	bareInput = s.Of(s.Background(s.Transparent), s.BorderWidth(0), s.Radius(0), titleText)
)

func (a *app) quickAddView() {
	v := a.view
	ui.Row().Style(quickField).Children(func() {
		ui.Box().Style(square).Children(func() { stillGlyph("plus", icons.plus, 14, pal.Faint) })
		ui.TextInputBase(v.quickAdd).Placeholder(func() string {
			if tag := v.tag.Get(); tag != "" {
				return locales.QuickAddTagPlaceholder(tag)
			}
			return locales.QuickAddPlaceholder()
		}).OnSubmit(func() { a.submitQuickAdd(todo.Today) }).OnTextKey(a.quickAddKey).
			Label(locales.QuickAdd).AutoFocus().Ref(&v.field).
			Style(bareInput, s.Grow(1), s.MinWidth(0), s.Padding(6, 0, 6, 2))
		iconButton("arrow.right", icons.arrow, locales.AddToToday).
			Disabled(func() bool { return strings.TrimSpace(v.quickAdd.Get()) == "" }).
			OnClick(func() { a.submitQuickAdd(todo.Today) })
	})
}

// quickAddKey takes the keys of the quick-add field that are not text: the
// arrows go to the list above it, and the modifiers of Enter choose the tier.
func (a *app) quickAddKey(k ui.TextKey) bool {
	switch {
	case k.Key == ui.KeyUp && k.Mods == 0:
		return a.selectEnd(-1)
	case k.Key == ui.KeyDown && k.Mods == 0:
		return a.selectEnd(0)
	case k.Key == ui.KeyEnter && k.Mods == ui.Alt:
		a.submitQuickAdd(todo.ThreeDay)
	case k.Key == ui.KeyEnter && k.Mods == ui.Cmd:
		a.submitQuickAdd(todo.Week)
	default:
		return false
	}
	return true
}

func (a *app) submitQuickAdd(tier todo.Tier) {
	v := a.view
	raw := v.quickAdd.Peek()
	if strings.TrimSpace(raw) == "" {
		return
	}
	if tag := v.tag.Peek(); tag != "" {
		raw += " #" + tag
	}
	err := a.store.Add(raw, tier)
	a.perform(err)
	if err == nil {
		v.quickAdd.Set("")
		v.field.Focus()
	}
}

// toolbarView is the panel's last line. Its buttons' fills reach past the
// edge, so their icons and text keep it.
func (a *app) toolbarView() {
	v := a.view
	ui.Row().Style(s.Height(control), s.Padding(0, edge-inset-6), s.Gap(2), s.Align(s.Center)).Children(func() {
		file := func() string { return "todos.md" }
		textButton("doc.text", icons.file, file, locales.OpenFile).OnClick(a.openTodoFile).ContextMenu(func(m *ui.Menu) {
			m.Item(locales.ShowInFolder()).OnClick(func() { mygo.Shell.ShowItemInFolder(a.store.Path()) })
			m.Item(locales.CopyPath()).OnClick(func() { mygo.Clipboard.WriteText(a.store.Path()) })
		})
		ui.Spacer()
		iconButton("figure.seated.side", icons.moves, locales.Moves).OnClick(a.openMoves)
		iconButton("slider.horizontal.3", icons.sliders, locales.Settings).OnClick(func() { v.showSettings.Set(!v.showSettings.Peek()) })
		iconButton("questionmark.circle", icons.help, locales.Help).OnClick(func() {
			v.showHelp.Set(!v.showHelp.Peek() || v.showSettings.Peek())
			v.showSettings.Set(false)
		})
		textButton("power", icons.quit, locales.Quit, locales.QuitHibi).OnClick(func() { mygo.App.Quit() })
	})
}

func (a *app) helpView() {
	ui.Column().Style(s.Padding(8, edge, 12, edge), s.Gap(8)).Children(func() {
		ui.Text(locales.HelpTitle).Style(heading)
		keys := keysFor(runtime.GOOS)
		home, _ := os.UserHomeDir()
		lines := []func() string{
			func() string { return locales.Help2(keys.enter, keys.altEnter, keys.cmdEnter) },
			func() string { return locales.Help3(keys.enter, keys.cmdDelete) },
			func() string { return locales.Help4(keys.cmdArrows) },
			locales.Help5, locales.Help6, locales.Help7, locales.Help8, locales.Help9,
			func() string { return locales.Help10(displayPath(a.store.Path(), home, runtime.GOOS)) },
		}
		if a.hotkey != "" {
			label := hotkeyLabel(a.hotkey, runtime.GOOS)
			lines = slices.Insert(lines, 0, func() string { return locales.Help1(label) })
		}
		for _, line := range lines {
			ui.Text(line).Style(note)
		}
	})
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
