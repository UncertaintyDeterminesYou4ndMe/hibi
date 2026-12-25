package main

import (
	"slices"

	"github.com/UncertaintyDeterminesYou4ndMe/hibi/internal/todo"
	"github.com/egoist/mygo/ui"
)

// The open tasks are put in order by dragging their rows, within a section
// or into another one shown. Completed tasks stay last and do not move.

// dropDot is the size of the dots at the ends of the line that shows where a
// dragged task goes, in the list's margins.
const dropDot = 6

// taskDrag is a task being dragged by its row: its ID.
type taskDrag uint64

// dropRow is the row of an open task, from top to bottom in the window.
type dropRow struct {
	id          uint64
	top, bottom float32
}

// dropSection is a section as a dragged task sees it: where it starts, its
// open tasks, and the line that shows a task would go last.
type dropSection struct {
	tier     todo.Tier
	top, end float32
	rows     []dropRow
}

// dropPlace is where a dragged task would go: before a task of a tier, or
// last in it (before 0). line is where the panel shows it.
type dropPlace struct {
	tier   todo.Tier
	before uint64
	line   float32
}

// placeAt finds where the task id would go with the pointer at y. ok is
// false where the task already is.
func placeAt(sections []dropSection, id uint64, y float32) (place dropPlace, ok bool) {
	if len(sections) == 0 {
		return dropPlace{}, false
	}
	to := sections[0]
	for _, next := range sections[1:] {
		if y >= next.top {
			to = next
		}
	}
	i := slices.IndexFunc(to.rows, func(r dropRow) bool { return y < (r.top+r.bottom)/2 })
	place = dropPlace{tier: to.tier, line: to.end}
	if i < 0 {
		i = len(to.rows)
	} else {
		place.before, place.line = to.rows[i].id, to.rows[i].top-rowGap/2
	}
	at := slices.IndexFunc(to.rows, func(r dropRow) bool { return r.id == id })
	stays := at >= 0 && (i == at || i == at+1)
	return place, !stays
}

// dropSections is where the list's sections and open tasks are now.
func (a *app) dropSections() []dropSection {
	v := a.view
	var sections []dropSection
	for _, e := range listEntries(v.data.Peek(), v.tag.Peek()) {
		el, ok := v.places[e.key()]
		if !ok || e.kind == entryNoMatch {
			continue
		}
		box := el.LayoutBounds()
		if n := len(sections); n == 0 || sections[n-1].tier != e.tier {
			sections = append(sections, dropSection{tier: e.tier, top: box.Y, end: box.Y})
		}
		to := &sections[len(sections)-1]
		switch {
		case e.kind == entryHeading:
			to.end = box.Y + box.H + rowGap/2
		case e.kind == entryTask && !e.item.Done:
			to.rows = append(to.rows, dropRow{e.item.ID, box.Y, box.Y + box.H})
			to.end = box.Y + box.H + rowGap/2
		}
	}
	return sections
}

// dropMark is the line that shows where the dragged task would go, y down
// from the list's top.
type dropMark struct {
	shown bool
	y     float32
}

// dropTasks takes the tasks dragged over the list: it shows where the task
// would go with a line, and puts it there as it drops.
func (a *app) dropTasks(list ui.Element) {
	drop := a.view.drop
	ui.OnCleanup(func() { drop.Set(dropMark{}) })
	list.OnDragMove(func(id taskDrag, at ui.Point) {
		place, moves := placeAt(a.dropSections(), uint64(id), at.Y)
		if !moves {
			drop.Set(dropMark{})
			return
		}
		drop.Set(dropMark{true, place.line - list.LayoutBounds().Y})
	}).OnDragOver(func(_ taskDrag, in bool) {
		if !in {
			drop.Set(dropMark{})
		}
	}).OnDrop(func(id taskDrag, at ui.Point) {
		drop.Set(dropMark{})
		place, moves := placeAt(a.dropSections(), uint64(id), at.Y)
		if t, ok := a.task(uint64(id)); ok && moves {
			a.perform(a.store.Place(uint64(id), t.tier, place.tier, place.before))
		}
	}).DrawOver(func(p *ui.Painter, r ui.Rect) {
		mark := drop.Peek()
		if !mark.shown {
			return
		}
		// The copy under the pointer covers most of the line: the dots in
		// the margins beside the rows show where it is.
		y := r.Y + mark.y
		p.Fill(ui.Rect{X: r.X + inset, Y: y - 1, W: r.W - 2*inset, H: 2}, pal.Ink, 1)
		for _, x := range []float32{r.X + 1, r.X + r.W - 1 - dropDot} {
			p.Fill(ui.Rect{X: x, Y: y - dropDot/2, W: dropDot, H: dropDot}, pal.Ink, dropDot/2)
		}
	})
	ui.Effect(func() { drop.Get(); list.Repaint() })
}
