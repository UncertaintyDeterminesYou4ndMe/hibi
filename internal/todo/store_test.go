package todo

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestRollover(t *testing.T) {
	now := time.Date(2026, 7, 18, 9, 0, 0, 0, time.Local)
	data := Data{
		TodayDate:     "2026-07-17",
		TodayItems:    []Item{{Text: "keep"}, {Text: "today done", Done: true}},
		ThreeDayItems: []Item{{Text: "three done", Done: true, Quadrant: Quadrant2}},
		WeekItems:     []Item{{Text: "week keep"}, {Text: "week done", Done: true}},
		ArchiveBody:   "### old\n\n- [x] existing",
	}
	rolled, changed := Rollover(data, now)
	if !changed || rolled.TodayDate != "2026-07-18" || len(rolled.TodayItems) != 1 ||
		len(rolled.ThreeDayItems) != 0 || len(rolled.WeekItems) != 1 {
		t.Fatalf("bad rollover: %#v", rolled)
	}
	for _, text := range []string{"### 2026-07-17", "today done", "three done", "week done", "existing"} {
		if !strings.Contains(rolled.ArchiveBody, text) {
			t.Errorf("archive missing %q", text)
		}
	}
	if len(data.TodayItems) != 2 || len(data.ThreeDayItems) != 1 {
		t.Fatal("rollover mutated input")
	}
	if same, changed := Rollover(rolled, now); changed || !same.SameContent(rolled) {
		t.Fatal("same-day rollover should be a no-op")
	}
}

func TestFileCreationAndRollover(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "todos.md")
	now := time.Date(2026, 7, 18, 9, 0, 0, 0, time.Local)
	data, err := LoadWithRollover(path, now)
	if err != nil || data.TodayDate != "2026-07-18" {
		t.Fatalf("create: data=%#v err=%v", data, err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
	old := data
	old.TodayDate = "2026-07-17"
	done := NewItem("finished")
	done.Done = true
	old.TodayItems = []Item{done}
	if err := Save(old, path); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadWithRollover(path, now)
	if err != nil || len(loaded.TodayItems) != 0 || !strings.Contains(loaded.ArchiveBody, "finished") {
		t.Fatalf("reload: data=%#v err=%v", loaded, err)
	}
}

func TestStoreActions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todos.md")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	changes := 0
	store.SetOnChange(func() { changes++ })
	if err := store.Add("写报告 #work #work !1", Today); err != nil {
		t.Fatal(err)
	}
	data := store.Snapshot()
	if len(data.TodayItems) != 1 {
		t.Fatal("add failed")
	}
	item := data.TodayItems[0]
	if item.Text != "写报告" || item.Quadrant != Quadrant1 || len(item.Tags) != 1 {
		t.Fatalf("added item=%#v", item)
	}
	if err := store.Toggle(item.ID, Today); err != nil {
		t.Fatal(err)
	}
	if err := store.SetQuadrant(item.ID, Quadrant3, Today); err != nil {
		t.Fatal(err)
	}
	if err := store.Move(item.ID, Today, Week); err != nil {
		t.Fatal(err)
	}
	changed, err := store.UpdateText(item.ID, "新正文 #next ⏱0m", Week)
	if err != nil || !changed {
		t.Fatalf("update changed=%v err=%v", changed, err)
	}
	if err := store.CreditFocusMinutes(item.ID, "新正文", Week, 5); err != nil {
		t.Fatal(err)
	}
	item = store.Snapshot().WeekItems[0]
	if !item.Done || item.Text != "新正文" || item.Quadrant != QuadrantNone ||
		item.FocusMinutes != 5 || len(item.Tags) != 1 || item.Tags[0] != "next" {
		t.Fatalf("updated item=%#v", item)
	}
	if err := store.Reload(); err != nil {
		t.Fatal(err)
	}
	if changes != 6 {
		t.Fatalf("watcher echo triggered a change: %d", changes)
	}
	if _, err := store.Delete(item.ID, Week); err != nil || len(store.Snapshot().WeekItems) != 0 {
		t.Fatalf("delete err=%v", err)
	}
}

// Restore puts a deleted task back where it was, with what it had.
func TestDeleteAndRestore(t *testing.T) {
	store, err := OpenStore(filepath.Join(t.TempDir(), "todos.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"一 #a !1", "二 ⏱5m", "三"} {
		if err := store.Add(text, Today); err != nil {
			t.Fatal(err)
		}
	}
	before := store.Snapshot().TodayItems
	deleted, err := store.Delete(before[1].ID, Today)
	if err != nil || deleted.Index != 1 || deleted.Item.Text != "二" {
		t.Fatalf("deleted=%#v err=%v", deleted, err)
	}
	if err := store.Restore(deleted); err != nil {
		t.Fatal(err)
	}
	after := store.Snapshot().TodayItems
	if len(after) != 3 || after[1].Text != "二" || after[1].FocusMinutes != 5 {
		t.Fatalf("after restore=%#v", after)
	}
	if missing, err := store.Delete(12345678, Today); err != nil || missing.Index != -1 {
		t.Fatalf("missing=%#v err=%v", missing, err)
	}
}

func TestFocusSettlement(t *testing.T) {
	if got := MinutesToCredit(125, false, 40); got != 2 {
		t.Fatalf("early credit=%d", got)
	}
	if got := MinutesToCredit(0, true, 40); got != 40 {
		t.Fatalf("natural credit=%d", got)
	}
	items := []Item{{Text: "same", FocusMinutes: 3}, {Text: "same"}}
	got := ApplyCredit(items, "same", 2)
	if got[0].FocusMinutes != 5 || got[1].FocusMinutes != 0 || items[0].FocusMinutes != 3 {
		t.Fatalf("credit=%v input=%v", got, items)
	}
}

func newOrderStore(t *testing.T, texts ...string) (*Store, func(Tier) []string, func(string) uint64) {
	t.Helper()
	store, err := OpenStore(filepath.Join(t.TempDir(), "todos.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range texts {
		if err := store.Add(text, Today); err != nil {
			t.Fatal(err)
		}
	}
	order := func(tier Tier) []string {
		out := []string{}
		data := store.Snapshot()
		for _, item := range *data.Items(tier) {
			out = append(out, item.Text)
		}
		return out
	}
	id := func(text string) uint64 {
		data := store.Snapshot()
		for _, tier := range []Tier{Today, ThreeDay, Week} {
			for _, item := range *data.Items(tier) {
				if item.Text == text {
					return item.ID
				}
			}
		}
		t.Fatalf("no task %q", text)
		return 0
	}
	return store, order, id
}

// Place puts a task where it was dropped, and the file keeps the order.
func TestPlace(t *testing.T) {
	store, order, id := newOrderStore(t, "一", "二", "三")
	check := func(tier Tier, want ...string) {
		t.Helper()
		if got := order(tier); !slices.Equal(got, want) {
			t.Fatalf("order=%v, want %v", got, want)
		}
	}
	place := func(text string, from, to Tier, before uint64) {
		t.Helper()
		if err := store.Place(id(text), from, to, before); err != nil {
			t.Fatal(err)
		}
	}
	place("三", Today, Today, id("一"))
	check(Today, "三", "一", "二")
	place("三", Today, Today, id("二"))
	check(Today, "一", "三", "二")
	place("一", Today, Today, 0)
	check(Today, "三", "二", "一")
	place("二", Today, Week, 0)
	place("一", Today, Week, id("二"))
	check(Today, "三")
	check(Week, "一", "二")
	place("一", Week, Week, id("一"))
	place("一", Week, Week, 12345678) // went away meanwhile
	if err := store.Place(12345678, Today, Week, 0); err != nil {
		t.Fatal(err)
	}
	check(Week, "一", "二")
	reread, err := OpenStore(store.Path())
	if err != nil {
		t.Fatal(err)
	}
	if got := reread.Snapshot().WeekItems; got[0].Text != "一" || got[1].Text != "二" {
		t.Fatalf("file order=%v", got)
	}
}

// A mark lifts a task as it is set, over the lower priorities; the user's
// order stands otherwise.
func TestQuadrantPlacesTask(t *testing.T) {
	store, order, id := newOrderStore(t, "甲", "乙", "丙 !2", "丁 !1")
	check := func(want ...string) {
		t.Helper()
		if got := order(Today); !slices.Equal(got, want) {
			t.Fatalf("order=%v, want %v", got, want)
		}
	}
	check("丁", "丙", "甲", "乙")
	if err := store.Place(id("丁"), Today, Today, 0); err != nil {
		t.Fatal(err)
	}
	check("丙", "甲", "乙", "丁") // dragged below, it stays there
	if err := store.SetQuadrant(id("丁"), Quadrant1, Today); err != nil {
		t.Fatal(err)
	}
	if _, err := store.UpdateText(id("丁"), "丁 改 !1", Today); err != nil {
		t.Fatal(err)
	}
	check("丙", "甲", "乙", "丁 改") // the same mark moves nothing
	if err := store.SetQuadrant(id("乙"), Quadrant1, Today); err != nil {
		t.Fatal(err)
	}
	check("乙", "丙", "甲", "丁 改")
	if err := store.SetQuadrant(id("乙"), QuadrantNone, Today); err != nil {
		t.Fatal(err)
	}
	check("乙", "丙", "甲", "丁 改")
}

// The minutes go to the task that was timed, wherever it is by then.
func TestCreditFindsTask(t *testing.T) {
	store, _, id := newOrderStore(t, "同名", "写报告")
	if err := store.Add("同名", ThreeDay); err != nil {
		t.Fatal(err)
	}
	timed := id("写报告")
	credit := func(id uint64, text string, tier Tier, minutes int) {
		t.Helper()
		if err := store.CreditFocusMinutes(id, text, tier, minutes); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.Place(timed, Today, Week, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := store.UpdateText(timed, "写周报", Week); err != nil {
		t.Fatal(err)
	}
	credit(timed, "写报告", Today, 5)      // moved and renamed since
	credit(12345678, "写周报", Today, 2)   // a new ID, in another tier
	credit(12345678, "同名", ThreeDay, 3) // of two alike, the one in its tier
	credit(12345678, "没有了", Today, 9)
	data := store.Snapshot()
	if data.WeekItems[0].FocusMinutes != 7 || data.ThreeDayItems[0].FocusMinutes != 3 || data.TodayItems[0].FocusMinutes != 0 {
		t.Fatalf("data=%#v", data)
	}
}

// An edit of the file outside Hibi leaves the other tasks who they were: the
// panel keeps their rows, and the timer the task it times.
func TestReloadKeepsTaskIDs(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todos.md")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"甲", "乙", "乙", "丙"} {
		if err := store.Add(text, Today); err != nil {
			t.Fatal(err)
		}
	}
	was := store.Snapshot().TodayItems
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	// 甲 is renamed, and 丙 is done.
	edited := strings.Replace(string(raw), "甲", "丁", 1)
	edited = strings.Replace(edited, "- [ ] 丙", "- [x] 丙", 1)
	if err := os.WriteFile(path, []byte(edited), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := store.Reload(); err != nil {
		t.Fatal(err)
	}
	seen := map[uint64]bool{}
	for i, item := range store.Snapshot().TodayItems {
		if seen[item.ID] {
			t.Errorf("two tasks have the ID %d", item.ID)
		}
		seen[item.ID] = true
		if same := item.ID == was[i].ID; same != (item.Text != "丁") {
			t.Errorf("%q: kept its ID = %v", item.Text, same)
		}
	}
}
