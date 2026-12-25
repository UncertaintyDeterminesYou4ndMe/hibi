package main

import (
	"image/png"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/UncertaintyDeterminesYou4ndMe/hibi/internal/todo"
	"github.com/UncertaintyDeterminesYou4ndMe/hibi/locales"
	"github.com/egoist/mygo/ui"
)

func TestPanelDragReordersTasks(t *testing.T) {
	a, tt := newPanelTestApp(t)
	for _, text := range []string{"甲", "乙", "丙", "完成的"} {
		if err := a.store.Add(text, todo.Today); err != nil {
			t.Fatal(err)
		}
	}
	if err := a.store.Add("本周的", todo.Week); err != nil {
		t.Fatal(err)
	}
	if err := a.store.Toggle(a.store.Snapshot().TodayItems[3].ID, todo.Today); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	at := func(text string) (x, y float32) {
		t.Helper()
		r, ok := tt.Find(text)
		if !ok {
			t.Fatalf("no %q in %q", text, tt.Texts())
		}
		return r.X + 4, r.Y + r.H/2
	}
	// carry presses on a task and moves it to dy off another one's middle.
	carry := func(text, over string, dy float32) (x, y float32) {
		t.Helper()
		x, y = at(text)
		tt.Press(ui.Point{X: x, Y: y}, 0)
		tt.MoveTo(ui.Point{X: x, Y: y + 6})
		_, y = at(over)
		y += dy
		tt.MoveTo(ui.Point{X: x, Y: y})
		return x, y
	}
	drag := func(text, over string, dy float32) {
		t.Helper()
		x, y := carry(text, over, dy)
		tt.Release(ui.Point{X: x, Y: y})
		tt.Advance(time.Second) // the rows glide to their places
	}
	check := func(want ...string) {
		t.Helper()
		var got []string
		for _, task := range a.visibleTasks() {
			got = append(got, task.item.Text)
		}
		if !slices.Equal(got, want) {
			t.Fatalf("tasks=%v, want %v", got, want)
		}
	}
	check("甲", "乙", "丙", "完成的", "本周的")
	drag("丙", "甲", -8) // to the top
	check("丙", "甲", "乙", "完成的", "本周的")
	drag("丙", "乙", -8) // between two
	check("甲", "丙", "乙", "完成的", "本周的")
	drag("丙", "乙", 8) // after the last open one
	check("甲", "乙", "丙", "完成的", "本周的")
	drag("甲", "完成的", 0) // over the done ones: last of the open ones
	check("乙", "丙", "甲", "完成的", "本周的")
	drag("乙", "丙", -8) // where it is
	check("乙", "丙", "甲", "完成的", "本周的")
	drag("完成的", "乙", -8) // done tasks stay
	check("乙", "丙", "甲", "完成的", "本周的")

	drag("丙", "本周的", -8) // into another section
	if got := a.store.Snapshot().WeekItems; len(got) != 2 || got[0].Text != "丙" {
		t.Fatalf("week=%v", got)
	}
	check("乙", "甲", "完成的", "丙", "本周的")

	x, y := carry("本周的", "甲", 6)
	if path := os.Getenv("HIBI_DRAG_PNG"); path != "" {
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
	}
	tt.Key(0, ui.KeyEscape) // gives the drag up, and closes nothing
	tt.Release(ui.Point{X: x, Y: y})
	check("乙", "甲", "完成的", "丙", "本周的")

	// A click still selects.
	if err := tt.Click("乙"); err != nil {
		t.Fatal(err)
	}
	if want := a.visibleTasks()[0].item.ID; a.view.selected.Peek() != want {
		t.Fatalf("a click selected %d, want %d", a.view.selected.Peek(), want)
	}
}

// Dropping into Today while it is empty puts the task there.
func TestPanelDragIntoEmptyToday(t *testing.T) {
	a, tt := newPanelTestApp(t)
	if err := a.store.Add("本周的", todo.Week); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	from, _ := tt.Find("本周的")
	to, ok := tt.Find("今天没有待办")
	if !ok {
		t.Fatalf("no empty state: %q", tt.Texts())
	}
	tt.Press(ui.Point{X: from.X + 4, Y: from.Y + 4}, 0)
	tt.MoveTo(ui.Point{X: from.X + 4, Y: from.Y - 4})
	tt.MoveTo(ui.Point{X: from.X + 4, Y: to.Y + 4})
	tt.Release(ui.Point{X: from.X + 4, Y: to.Y + 4})
	tt.Frame()
	if data := a.store.Snapshot(); len(data.TodayItems) != 1 || len(data.WeekItems) != 0 {
		t.Fatalf("data=%#v", data)
	}
}

// A task keeps its timer when it is dragged to another section: its row
// still shows the mark, and the minutes go to it.
func TestPanelDragKeepsTimer(t *testing.T) {
	a, tt := newPanelTestApp(t)
	if err := a.store.Add("计时的", todo.Today); err != nil {
		t.Fatal(err)
	}
	if err := a.store.Add("本周的", todo.Week); err != nil {
		t.Fatal(err)
	}
	a.pomodoro.StartTask(a.store.Snapshot().TodayItems[0], todo.Today, 40)
	defer a.pomodoro.Stop()
	setRemaining(a.pomodoro, 30*60)
	tt.Frame()
	// The header names the timed task too: its check button is in the row.
	from, ok := tt.Find(locales.ToggleTask("计时的"))
	if !ok {
		t.Fatal("no row for the timed task")
	}
	to, _ := tt.Find("本周的")
	x := from.X + 4
	tt.Press(ui.Point{X: x, Y: from.Y + 4}, 0)
	tt.MoveTo(ui.Point{X: x, Y: from.Y + 12})
	tt.MoveTo(ui.Point{X: x, Y: to.Y})
	tt.Release(ui.Point{X: x, Y: to.Y})
	tt.Frame()
	week := a.store.Snapshot().WeekItems
	if len(week) != 2 || week[0].Text != "计时的" {
		t.Fatalf("week=%v", week)
	}
	if _, ok := tt.Find(locales.TimingThisTask()); !ok {
		t.Fatalf("the row lost its timer mark: %q", tt.Texts())
	}
	a.pomodoro.Stop()
	if got := a.store.Snapshot().WeekItems[0].FocusMinutes; got != 10 {
		t.Fatalf("credited %d minutes, want 10", got)
	}
}
