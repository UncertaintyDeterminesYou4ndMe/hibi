package main

import (
	"fmt"
	"runtime"
	"slices"
	"strings"

	"github.com/UncertaintyDeterminesYou4ndMe/hibi/internal/todo"
	"github.com/UncertaintyDeterminesYou4ndMe/hibi/locales"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// tiers are the sections, in the order the panel shows them.
var tiers = []todo.Tier{todo.Today, todo.ThreeDay, todo.Week}

// entry is a line of the task list: a task, the heading of a section, or
// what it says while empty. The list is one flat run of them, so that a task
// keeps its row, and glides, as it moves to another section.
type entry struct {
	kind entryKind
	tier todo.Tier
	item todo.Item // of entryTask
	// first is the first line of its section, which stands off the one above.
	first bool
}

type entryKind int

const (
	entryTask entryKind = iota
	entryHeading
	entryEmptyToday
	entryNoMatch
)

// entryKey tells an entry from the others; id is a task's.
type entryKey struct {
	kind entryKind
	tier todo.Tier
	id   uint64
}

func (e entry) key() entryKey {
	if e.kind == entryTask {
		return entryKey{kind: entryTask, id: e.item.ID}
	}
	return entryKey{kind: e.kind, tier: e.tier}
}

// Equal has a row wake only as what it shows changes.
func (e entry) Equal(o entry) bool {
	return e.kind == o.kind && e.tier == o.tier && e.first == o.first && e.item.ID == o.item.ID && e.item.SameContent(o.item)
}

// listEntries are the lines of the list: Today, without a heading, then the
// sections that hold tasks. Filtered by a tag, every section has a heading.
func listEntries(data todo.Data, tag string) []entry {
	var entries []entry
	for _, tier := range tiers {
		items := todo.FilteredItems(data, tier, tag)
		at := len(entries)
		switch {
		case len(items) == 0 && tier == todo.Today && tag == "":
			entries = append(entries, entry{kind: entryEmptyToday, tier: tier})
		case len(items) > 0 && (tier != todo.Today || tag != ""):
			entries = append(entries, entry{kind: entryHeading, tier: tier})
		}
		for _, item := range items {
			entries = append(entries, entry{tier: tier, item: item})
		}
		if at > 0 && at < len(entries) {
			entries[at].first = true
		}
	}
	if len(entries) == 0 {
		entries = append(entries, entry{kind: entryNoMatch})
	}
	return entries
}

// taskRef is one task as the panel lists it.
type taskRef struct {
	tier todo.Tier
	item todo.Item
}

// visibleTasks lists the tasks the panel shows, in its order, which is the
// order the arrow keys move through.
func (a *app) visibleTasks() []taskRef {
	var tasks []taskRef
	for _, tier := range tiers {
		for _, item := range todo.FilteredItems(a.view.data.Peek(), tier, a.view.tag.Peek()) {
			tasks = append(tasks, taskRef{tier, item})
		}
	}
	return tasks
}

// task finds a task by its ID, in whatever tier it is now.
func (a *app) task(id uint64) (taskRef, bool) {
	data := a.view.data.Peek()
	for _, tier := range tiers {
		for _, item := range *data.Items(tier) {
			if item.ID == id {
				return taskRef{tier, item}, true
			}
		}
	}
	return taskRef{}, false
}

// listView is the task list. It takes the keyboard from the quick-add
// field's arrows (listKey); it is out of Tab's way, and the selected row
// shows that it has it.
func (a *app) listView() {
	v := a.view
	entries := ui.NewMemoFunc(func() []entry { return listEntries(v.data.Get(), v.tag.Get()) },
		func(a, b []entry) bool { return slices.EqualFunc(a, b, entry.Equal) })
	list := ui.Column().Focusable().TabStop(false).FocusRing(false).Role(ui.RoleList).Ref(&v.list).OnKey(a.listKey).
		Style(s.Padding(inset), s.Gap(rowGap))
	// Tells the rows apart from the element: Focused and FocusWithin follow
	// it for every row, and this for the two whose selection changed.
	shown := ui.NewSelector(ui.NewMemo(func() uint64 {
		if id := v.selected.Get(); id != 0 && list.FocusWithin() {
			return id
		}
		return 0
	}))
	list.Children(func() {
		ui.ForStore(entries, entry.key, func(e *ui.Store[entry]) {
			key := e.Peek().key()
			var el ui.Element
			switch key.kind {
			case entryTask:
				el = a.taskRow(e, key.id, func() bool { return shown.Is(key.id) })
			case entryHeading:
				el = ui.Text(func() string { return tierName(key.tier) }).Style(heading, s.Padding(4, inset, 2, inset))
			case entryEmptyToday:
				el = emptyState(locales.EmptyToday, func() string { return locales.EmptyTodayHint(keysFor(runtime.GOOS).enter) })
			default:
				el = emptyState(locales.EmptyFilter, nil)
			}
			first := e.Select(func(e *entry) bool { return e.first })
			el.Style(glide, s.Enter(s.Opacity(0)), s.Exit(s.Opacity(0)), s.MarginTop(func() float32 {
				if first.Get() {
					return 10
				}
				return 0
			}))
			v.places[key] = el
			ui.OnCleanup(func() {
				if v.places[key] == el {
					delete(v.places, key)
				}
			})
		})
	})
	a.dropTasks(list)
	// After the write that asked for it: the row may have moved with it.
	ui.Watch(v.reveal.Get, func(int, int) {
		if row, ok := v.places[entryKey{id: v.selected.Peek()}]; ok {
			row.ScrollIntoView(ui.ScrollIntoViewOptions{})
		}
	})
}

// emptyState says that a list is empty, and what to do about it.
func emptyState(text, hint func() string) ui.Element {
	return ui.Column().Style(s.Padding(20, inset), centered, s.Gap(4)).Children(func() {
		ui.Text(text).Style(note, s.FontSize(textBody))
		if hint != nil {
			ui.Text(hint).Style(note)
		}
	})
}

const checkSize = 14

var (
	taskRowStyle = s.Of(s.MinHeight(rowHeight), s.Gap(2), s.Align(s.Center), s.Padding(5, inset), rowFill)
	// ring is a task's check circle: a ring while open, Ink under the
	// pointer, and filled with a check once done; one size either way.
	ring     = s.Of(s.Width(checkSize), s.Height(checkSize), centered, s.Radius(checkSize/2), s.BorderWidth(1.5), s.BorderColor(pal.Faint), s.GroupHover(s.BorderColor(pal.Ink)), quick)
	ringDone = s.Of(s.Background(pal.Faint), s.GroupHover(s.BorderColor(pal.Faint)))
	tick     = s.Of(s.Width(10), s.Height(10), s.TextColor(pal.Paper), s.Opacity(0), s.Scale(0.4),
		ui.Animate(&ui.Transition{Animation: ui.Snappy, Opacity: true, Pose: true}))
	tickDone = s.Of(s.Opacity(1), s.Scale(1))

	taskText     = s.Of(titleText, quick)
	taskTextDone = s.Of(s.TextColor(pal.Muted), s.Strikethrough(true))

	// A row's actions show under the pointer and on the selected row. They
	// keep their room, so that the text wraps the same either way.
	rowAction      = s.Of(s.Opacity(0), s.GroupHover(s.Opacity(1)), quick)
	rowActionShown = s.Opacity(1)
	rowActionGone  = s.Of(s.Opacity(0), s.GroupHover(s.Opacity(0)))
)

// rowActionsWidth holds a row's two action buttons.
const rowActionsWidth = 2*control + 2

func (a *app) taskRow(e *ui.Store[entry], id uint64, selected func() bool) ui.Element {
	v := a.view
	item := func() todo.Item { return e.Peek().item }
	text := e.Select(func(e *entry) string { return e.item.Text })
	done := e.Select(func(e *entry) bool { return e.item.Done })
	quadrant := e.Select(func(e *entry) todo.Quadrant { return e.item.Quadrant })
	editing := ui.NewMemo(func() bool { return v.editing.Get() == id })
	dragging := ui.NewSignal(false)

	row := ui.Row().Group().Role(ui.RoleListItem).AccessSelected(selected).Style(taskRowStyle,
		s.When(selected, rowFillSelected),
		// Dim in its place; the copy under the pointer is not.
		s.When(dragging, s.Opacity(0.3), s.Background(pal.Surface)))
	row.Children(func() {
		ui.Box().Style(s.Width(2), s.Height(16), s.Radius(1), s.NoShrink(true), quick, s.Background(func() s.Color {
			if done.Get() {
				return s.Transparent
			}
			return pal.quadrantColor(int(quadrant.Get()))
		}))
		// A group of its own: its ring follows the pointer over the button.
		ui.ButtonBase().Group().Label(func() string { return locales.ToggleTask(text.Get()) }).Tooltip(locales.ToggleTaskTip).
			OnClick(func() { a.toggleTask(id) }).Style(square, s.Radius(innerRadius), s.NoShrink(true)).Children(func() {
			ui.Box().Style(ring, s.When(done, ringDone)).Children(func() {
				ui.Icon(icons.check).Style(tick, s.When(done, tickDone))
			})
		})
		ui.Show(editing, a.taskEditor, func() { a.taskContent(e, text, done) })
		a.taskActions(id, done, editing, func() bool { return selected() && !dragging.Get() }, dragging)
	})
	row.OnClick(func() {
		// A click on the list focuses it; select the row, so the keys that
		// follow act on it rather than on nothing.
		if v.editing.Peek() == 0 {
			a.selectTask(id)
		}
	})
	row.OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerRelease && ev.Button == 0 && ev.Clicks == 2 {
			a.beginEdit(id)
		}
	})
	row.DragFrom(func() any {
		if done.Peek() || editing.Peek() {
			return nil // completed tasks stay last
		}
		return taskDrag(id)
	}).OnDragging(dragging.Set).DragLook(s.Opacity(0.97), s.Background(pal.Surface), s.Radius(radius),
		s.Shadow(s.BoxShadow{Y: 3, Blur: 10, Color: s.RGBA(0, 0, 0, 0.18)}))
	row.ContextMenu(func(m *ui.Menu) { a.taskMenu(m, id, item()) })
	return row
}

var (
	taskBody = s.Of(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(6), s.Wrap(true), s.Align(s.Baseline), s.Padding(0, 0, 0, 2))
	tagLook  = s.Of(note, s.Hover(s.TextColor(pal.Ink), s.Underline(true)))
)

// taskContent is a task's text, its tags and the time it took.
func (a *app) taskContent(e *ui.Store[entry], text ui.Reader[string], done ui.Reader[bool]) {
	tag := a.view.tag
	tags := e.SelectFunc(func(e *entry) []string { return e.item.Tags }, slices.Equal)
	minutes := e.Select(func(e *entry) int { return e.item.FocusMinutes })
	ui.Row().Style(taskBody).Children(func() {
		ui.Text(text.Get).Style(taskText, s.When(done.Get, taskTextDone))
		ui.For(tags, func(tag string) string { return tag }, func(name string) {
			ui.ButtonBase().Label(func() string { return locales.FilterTag(name) }).Style(tagLook).OnClick(func() {
				if tag.Peek() == name {
					tag.Set("")
				} else {
					tag.Set(name)
				}
			}).Children(func() { ui.Text("#" + name) })
		})
		ui.Show(func() bool { return minutes.Get() > 0 }, func() {
			ui.Text(func() string { return fmt.Sprintf("%dm", minutes.Get()) }).Style(monoNote)
		})
	})
}

// taskActions are at a row's end: delete, then the most used one, which
// starts the task, or marks the task being timed and stays.
func (a *app) taskActions(id uint64, done, editing ui.Reader[bool], shown func() bool, dragging *ui.Signal[bool]) {
	timer := a.view.timer
	running := func() bool { return faceOf(timer.Get().Phase) == faceFocus }
	bound := ui.NewMemo(func() bool { return running() && timer.Get().BoundTaskID == id })
	// Out of Tab's way: the keyboard has F and ⌘⌫ for them.
	action := func(b ui.Element) ui.Element {
		return b.TabStop(false).Style(rowAction, s.When(shown, rowActionShown), s.When(dragging, rowActionGone))
	}
	ui.Row().Style(s.Width(rowActionsWidth), s.Gap(2), s.NoShrink(true), s.Align(s.Center), s.Justify(s.End)).Children(func() {
		ui.Show(func() bool { return !editing.Get() }, func() {
			action(iconButton("trash", icons.trash, locales.DeleteTask)).OnClick(func() { a.deleteTask(id) })
			ui.Show(bound, func() {
				ui.Box().Label(locales.TimingThisTask).Style(square).Children(func() { stillGlyph("timer", icons.timer, 14, pal.Ink) })
			}, func() {
				action(iconButton("play.fill", icons.play, func() string {
					if running() {
						return locales.TimeThisTask()
					}
					return locales.StartFocus()
				})).Disabled(done.Get).OnClick(func() { a.timeTask(id, 0) })
			})
		})
	})
}

func (a *app) taskMenu(m *ui.Menu, id uint64, item todo.Item) {
	m.Item(locales.MenuEdit()).OnClick(func() { a.beginEdit(id) })
	m.Submenu(locales.StartFocus(), func(m *ui.Menu) {
		for _, minutes := range focusPresets {
			m.Item(locales.Minutes(minutes)).Disabled(item.Done).OnClick(func() { a.timeTask(id, minutes) })
		}
	})
	m.Submenu(locales.MenuQuadrant(), func(m *ui.Menu) {
		for i, label := range []string{locales.Quadrant1(), locales.Quadrant2(), locales.Quadrant3(), locales.Quadrant4()} {
			quadrant := todo.Quadrant(i + 1)
			m.Item(label).Radio(item.Quadrant == quadrant).OnClick(func() { a.setQuadrant(id, quadrant) })
		}
		m.Item(locales.ClearQuadrant()).OnClick(func() { a.setQuadrant(id, todo.QuadrantNone) })
	})
	m.Submenu(locales.MenuMoveTo(), func(m *ui.Menu) {
		t, _ := a.task(id)
		for _, target := range tiers {
			if target != t.tier {
				m.Item(tierName(target)).OnClick(func() { a.moveTask(id, target) })
			}
		}
	})
	m.Separator()
	m.Item(locales.MenuDelete()).Danger().OnClick(func() { a.deleteTask(id) })
}

// The changes of a task, by its ID.

func (a *app) toggleTask(id uint64) {
	if t, ok := a.task(id); ok {
		a.perform(a.store.Toggle(id, t.tier))
	}
}

func (a *app) setQuadrant(id uint64, quadrant todo.Quadrant) {
	if t, ok := a.task(id); ok {
		a.perform(a.store.SetQuadrant(id, quadrant, t.tier))
	}
}

func (a *app) moveTask(id uint64, to todo.Tier) {
	if t, ok := a.task(id); ok {
		a.perform(a.store.Move(id, t.tier, to))
	}
}

func (a *app) timeTask(id uint64, minutes int) {
	if t, ok := a.task(id); ok && !t.item.Done {
		a.pomodoro.StartTask(t.item, t.tier, minutes)
	}
}

// deleteTask deletes a task and offers to bring it back.
func (a *app) deleteTask(id uint64) {
	t, ok := a.task(id)
	if !ok {
		return
	}
	deleted, err := a.store.Delete(id, t.tier)
	a.perform(err)
	if err != nil || deleted.Index < 0 {
		return
	}
	status := locales.StatusDeleted(truncateRunes(deleted.Item.Text, 14))
	a.view.undo.Set(&undoDelete{deleted, status})
	a.setStatus(status)
	a.sync()
}

// undoDeleteTask puts the task deleted last back where it was.
func (a *app) undoDeleteTask() {
	if undo := a.view.undo.Peek(); undo != nil {
		a.perform(a.store.Restore(undo.deleted))
	}
}

// undoDelete is the task deleted last, and what the status line says of it.
type undoDelete struct {
	deleted todo.Deleted
	status  string
}

// selectTask puts the keyboard's selection on a task, scrolls to it and
// gives the list the keyboard.
func (a *app) selectTask(id uint64) {
	v := a.view
	v.selected.Set(id)
	a.revealSelected()
	v.list.Focus(ui.FocusOptions{PreventScroll: true})
}

func (a *app) revealSelected() { a.view.reveal.Update(func(n int) int { return n + 1 }) }

// selectEnd selects the first task (0) or the last (-1), and reports
// whether there is any.
func (a *app) selectEnd(end int) bool {
	tasks := a.visibleTasks()
	if len(tasks) == 0 {
		return false
	}
	if end < 0 {
		end = len(tasks) - 1
	}
	a.selectTask(tasks[end].item.ID)
	return true
}

func (a *app) focusQuickAdd() {
	a.view.selected.Set(0)
	a.view.field.Focus()
}

// listKey handles the keys of the focused task list: the arrows move the
// selection, and the other keys act on the selected task, once however long
// they are held. The arrows of the quick-add field start it (quickAddKey).
func (a *app) listKey(ev ui.KeyEvent) bool {
	v := a.view
	if v.editing.Peek() != 0 {
		return false
	}
	plain, cmd := ev.Mods == 0, ev.Mods == ui.Cmd
	if cmd && ev.Key == ui.KeyZ && v.undo.Peek() != nil {
		a.undoDeleteTask()
		return true
	}
	if plain && ev.Key == ui.KeyEscape {
		if v.selected.Peek() == 0 && len(a.visibleTasks()) == 0 {
			return false
		}
		a.focusQuickAdd()
		return true
	}
	tasks := a.visibleTasks()
	i := slices.IndexFunc(tasks, func(t taskRef) bool { return t.item.ID == v.selected.Peek() })
	if i < 0 {
		// Nothing selected yet, or the selected task went away.
		switch {
		case plain && ev.Key == ui.KeyDown:
			return a.selectEnd(0)
		case plain && ev.Key == ui.KeyUp:
			return a.selectEnd(-1)
		}
		return false
	}
	t := tasks[i]
	id := t.item.ID
	switch {
	case plain && ev.Key == ui.KeyUp:
		if i > 0 {
			a.selectTask(tasks[i-1].item.ID)
		}
		return true
	case plain && ev.Key == ui.KeyDown:
		if i+1 < len(tasks) {
			a.selectTask(tasks[i+1].item.ID)
		} else {
			a.focusQuickAdd() // the field is below the list
		}
		return true
	}
	var act func()
	switch {
	case cmd && ev.Key == ui.KeyUp:
		act = func() { a.shiftTask(t, -1) }
	case cmd && ev.Key == ui.KeyDown:
		act = func() { a.shiftTask(t, 1) }
	case cmd && ev.Key == ui.KeyBackspace:
		act = func() {
			a.deleteTask(id)
			if rest := slices.Delete(slices.Clone(tasks), i, i+1); len(rest) > 0 {
				a.selectTask(rest[min(i, len(rest)-1)].item.ID)
			} else {
				a.focusQuickAdd()
			}
		}
	case !plain:
	case ev.Key == ui.KeySpace:
		act = func() { a.toggleTask(id); a.revealSelected() } // done tasks sort last
	case ev.Key == ui.KeyEnter:
		act = func() { a.beginEdit(id) }
	case ev.Key == ui.KeyF:
		act = func() { a.timeTask(id, 0) }
	default:
		if q := slices.Index([]ui.Key{ui.Key0, ui.Key1, ui.Key2, ui.Key3, ui.Key4}, ev.Key); q >= 0 {
			act = func() { a.setQuadrant(id, todo.Quadrant(q)); a.revealSelected() }
		}
	}
	if act == nil {
		return false
	}
	if !ev.Repeat {
		act()
	}
	return true
}

// shiftTask moves a task to the section above (step -1) or below (step 1),
// in the order the panel shows them. The selection goes with it.
func (a *app) shiftTask(t taskRef, step int) {
	if i := slices.Index(tiers, t.tier) + step; i >= 0 && i < len(tiers) {
		a.moveTask(t.item.ID, tiers[i])
		a.revealSelected()
	}
}

// taskEditor edits a task in its row: a text area without a look, at the
// task text's size. It wraps as the text did, so the row keeps its height
// and the text its place. Enter saves rather than breaking the line, Escape
// gives the edit up, and leaving it saves.
func (a *app) taskEditor() {
	ui.TextAreaBase(a.view.editText).Lines(1, 12).OnTextKey(func(k ui.TextKey) bool {
		switch k.Key {
		case ui.KeyEnter:
			a.finishEdit(true)
		case ui.KeyEscape:
			a.finishEdit(false)
		default:
			return false
		}
		a.view.list.Focus(ui.FocusOptions{PreventScroll: true}) // back to the list the edit started from
		return true
	}).Label(locales.EditTask).AutoFocus().OnFocus(func(in bool) {
		if !in {
			a.finishEdit(true)
		}
	}).Style(titleText, s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Padding(0, 0, 0, 2))
}

func (a *app) beginEdit(id uint64) {
	v := a.view
	if v.editing.Peek() == id {
		return
	}
	a.finishEdit(true)
	t, ok := a.task(id)
	if !ok {
		return
	}
	v.selected.Set(id)
	v.editText.Set(t.item.EditableText())
	v.editing.Set(id)
	a.editingActive.Store(true)
}

func (a *app) finishEdit(save bool) {
	v := a.view
	id := v.editing.Peek()
	if id == 0 {
		return
	}
	v.editing.Set(0)
	a.editingActive.Store(false)
	if t, ok := a.task(id); ok && save {
		// A task is one line in todos.md: a pasted line break becomes a space.
		raw := strings.Join(strings.Fields(v.editText.Peek()), " ")
		if raw != t.item.EditableText() {
			changed, err := a.store.UpdateText(id, raw, t.tier)
			if err != nil {
				a.perform(err)
			} else if !changed {
				a.setStatus(locales.StatusEmptyTextKept())
			}
		}
	}
	if a.reloadPending.Swap(false) {
		a.reloadFromDisk()
	}
	a.sync()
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
