package main

import (
	"image/png"
	"os"
	"slices"
	"testing"

	"github.com/UncertaintyDeterminesYou4ndMe/hibi/internal/todo"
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
		tt.Press(x, y)
		tt.Move(x, y+6)
		_, y = at(over)
		y += dy
		tt.Move(x, y)
		return x, y
	}
	drag := func(text, over string, dy float32) {
		t.Helper()
		tt.Release(carry(text, over, dy))
		tt.Frame()
	}
	check := func(want ...string) {
		t.Helper()
		var got []string
		for _, task := range a.visibleTasks(a.store.Snapshot()) {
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
	tt.Release(x, y)
	check("乙", "甲", "完成的", "丙", "本周的")

	// A click still selects.
	if err := tt.Click("乙"); err != nil {
		t.Fatal(err)
	}
	if want := a.visibleTasks(a.store.Snapshot())[0].item.ID; a.selID != want {
		t.Fatalf("a click selected %d, want %d", a.selID, want)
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
	tt.Press(from.X+4, from.Y+4)
	tt.Move(from.X+4, from.Y-4)
	tt.Move(from.X+4, to.Y+4)
	tt.Release(from.X+4, to.Y+4)
	tt.Frame()
	if data := a.store.Snapshot(); len(data.TodayItems) != 1 || len(data.WeekItems) != 0 {
		t.Fatalf("data=%#v", data)
	}
}
