// Package todo implements Hibi's Markdown-backed task model without any UI
// dependencies, so parsing, persistence and timer settlement stay testable.
package todo

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"sync/atomic"
	"time"
)

// Quadrant is an Eisenhower priority marker. Zero means unclassified.
type Quadrant int

const (
	QuadrantNone Quadrant = iota
	Quadrant1
	Quadrant2
	Quadrant3
	Quadrant4
)

// Tier is one of the three time horizons shown by Hibi.
type Tier int

const (
	Today Tier = iota
	ThreeDay
	Week
)

var nextItemID atomic.Uint64

// Item is one Markdown task. ID is deliberately session-local: the file format
// stays plain Markdown, and a task read from an external edit keeps its ID by
// its text (Data.keepIDs).
type Item struct {
	ID           uint64
	Text         string
	Done         bool
	Quadrant     Quadrant
	FocusMinutes int
	Tags         []string
}

func NewItem(text string) Item {
	return Item{ID: nextItemID.Add(1), Text: text}
}

func (i Item) SameContent(other Item) bool {
	return i.Text == other.Text && i.Done == other.Done &&
		i.Quadrant == other.Quadrant && i.FocusMinutes == other.FocusMinutes &&
		slices.Equal(i.Tags, other.Tags)
}

// EditableText omits the timer-owned duration marker, matching quick-add input.
func (i Item) EditableText() string {
	parts := []string{i.Text}
	for _, tag := range i.Tags {
		parts = append(parts, "#"+tag)
	}
	if i.Quadrant != QuadrantNone {
		parts = append(parts, fmt.Sprintf("!%d", i.Quadrant))
	}
	return strings.Join(parts, " ")
}

// Data is the complete interoperable contents of ~/todos.md.
type Data struct {
	TodayDate     string
	TodayItems    []Item
	ThreeDayItems []Item
	WeekItems     []Item
	ArchiveBody   string
}

func Empty(todayDate string) Data {
	return Data{TodayDate: todayDate}
}

func (d Data) Clone() Data {
	cloneItems := func(items []Item) []Item {
		if items == nil {
			return nil
		}
		out := make([]Item, len(items))
		for i, item := range items {
			out[i] = item
			out[i].Tags = slices.Clone(item.Tags)
		}
		return out
	}
	d.TodayItems = cloneItems(d.TodayItems)
	d.ThreeDayItems = cloneItems(d.ThreeDayItems)
	d.WeekItems = cloneItems(d.WeekItems)
	return d
}

func (d Data) SameContent(other Data) bool {
	if d.TodayDate != other.TodayDate || d.ArchiveBody != other.ArchiveBody {
		return false
	}
	same := func(a, b []Item) bool {
		if len(a) != len(b) {
			return false
		}
		for i := range a {
			if !a[i].SameContent(b[i]) {
				return false
			}
		}
		return true
	}
	return same(d.TodayItems, other.TodayItems) &&
		same(d.ThreeDayItems, other.ThreeDayItems) && same(d.WeekItems, other.WeekItems)
}

// Same reports whether two snapshots hold the same tasks, by their IDs, with
// the same content.
func (d Data) Same(other Data) bool {
	ids := func(a, b []Item) bool {
		return slices.EqualFunc(a, b, func(a, b Item) bool { return a.ID == b.ID })
	}
	return d.SameContent(other) && ids(d.TodayItems, other.TodayItems) &&
		ids(d.ThreeDayItems, other.ThreeDayItems) && ids(d.WeekItems, other.WeekItems)
}

// keepIDs gives the tasks of d, read from the file, the IDs of the same tasks
// in old, so that an edit of the file leaves the others who they were: the
// one being timed, the one selected. A task is the same by its text, first in
// its own tier, then in the others, as one the edit moved.
func (d *Data) keepIDs(old Data) {
	tiers := []Tier{Today, ThreeDay, Week}
	taken := map[uint64]bool{}
	kept := map[*Item]bool{}
	match := func(to, from Tier) {
		for i := range *d.Items(to) {
			item := &(*d.Items(to))[i]
			if kept[item] {
				continue
			}
			for _, was := range *old.Items(from) {
				if was.Text == item.Text && !taken[was.ID] {
					item.ID, taken[was.ID], kept[item] = was.ID, true, true
					break
				}
			}
		}
	}
	for _, tier := range tiers {
		match(tier, tier)
	}
	for _, to := range tiers {
		for _, from := range tiers {
			match(to, from)
		}
	}
}

func (d *Data) Items(tier Tier) *[]Item {
	switch tier {
	case Today:
		return &d.TodayItems
	case ThreeDay:
		return &d.ThreeDayItems
	case Week:
		return &d.WeekItems
	default:
		panic("invalid todo tier")
	}
}

func TodayDate(now time.Time) string { return now.Format("2006-01-02") }

// rank orders the quadrants: 1 to 4, then none.
func (q Quadrant) rank() int {
	if q >= Quadrant1 && q <= Quadrant4 {
		return int(q) - 1
	}
	return 4
}

// Sorted returns the display order: the file's order, which dragging a task
// changes, with the completed tasks last.
func Sorted(items []Item) []Item {
	out := slices.Clone(items)
	sort.SliceStable(out, func(i, j int) bool { return !out[i].Done && out[j].Done })
	return out
}

// insertByQuadrant puts item before the first open task of a lower priority,
// or last. So a mark lifts a task as it is set, and the user can still drag
// the task elsewhere after.
func insertByQuadrant(items []Item, item Item) []Item {
	i := slices.IndexFunc(items, func(other Item) bool {
		return !other.Done && other.Quadrant.rank() > item.Quadrant.rank()
	})
	if i < 0 {
		return append(items, item)
	}
	return slices.Insert(items, i, item)
}

// requadrant gives the task at i a quadrant. A new mark moves the task to
// its place by priority; without a mark it stays where it is.
func requadrant(items []Item, i int, quadrant Quadrant) []Item {
	if items[i].Quadrant == quadrant {
		return items
	}
	items[i].Quadrant = quadrant
	if quadrant == QuadrantNone {
		return items
	}
	item := items[i]
	return insertByQuadrant(slices.Delete(items, i, i+1), item)
}

// Rollover carries unfinished tasks forward and prepends one archive block
// containing all completed tasks when the today section's date changes.
func Rollover(input Data, now time.Time) (Data, bool) {
	data := input.Clone()
	current := TodayDate(now)
	if data.TodayDate == current {
		return data, false
	}
	oldDate := data.TodayDate
	var archived []Item
	for _, tier := range []Tier{Today, ThreeDay, Week} {
		items := data.Items(tier)
		kept := (*items)[:0]
		for _, item := range *items {
			if item.Done {
				archived = append(archived, item)
			} else {
				kept = append(kept, item)
			}
		}
		*items = kept
	}
	if len(archived) > 0 {
		if oldDate == "" {
			oldDate = current
		}
		lines := []string{"### " + oldDate, ""}
		for _, item := range archived {
			lines = append(lines, SerializeItem(item))
		}
		block := strings.Join(lines, "\n")
		if data.ArchiveBody == "" {
			data.ArchiveBody = block
		} else {
			data.ArchiveBody = block + "\n\n" + data.ArchiveBody
		}
	}
	data.TodayDate = current
	return data, true
}

// MinutesToCredit credits a naturally completed session in full; an early stop
// credits only whole elapsed minutes.
func MinutesToCredit(elapsedSeconds int, completedNaturally bool, sessionMinutes int) int {
	if completedNaturally {
		return sessionMinutes
	}
	return max(0, elapsedSeconds/60)
}

// ApplyCredit updates the first exact text match, as the original file-backed
// implementation does when IDs have changed after an external edit.
func ApplyCredit(items []Item, matchingText string, minutes int) []Item {
	out := slices.Clone(items)
	if minutes <= 0 {
		return out
	}
	for i := range out {
		if out[i].Text == matchingText {
			out[i].FocusMinutes += minutes
			break
		}
	}
	return out
}
