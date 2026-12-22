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

// taskDrag is a task being dragged by its row.
type taskDrag struct {
	id   uint64
	tier todo.Tier
}

// dropRow is the row of an open task in the frame before, from top to
// bottom in the window.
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

// placeAt finds where drag would go with the pointer at y. ok is false where
// the task already is.
func placeAt(sections []dropSection, drag taskDrag, y float32) (place dropPlace, ok bool) {
	if len(sections) == 0 {
		return dropPlace{}, false
	}
	s := sections[0]
	for _, next := range sections[1:] {
		if y >= next.top {
			s = next
		}
	}
	i := slices.IndexFunc(s.rows, func(r dropRow) bool { return y < (r.top+r.bottom)/2 })
	place = dropPlace{tier: s.tier, line: s.end}
	if i < 0 {
		i = len(s.rows)
	} else {
		place.before, place.line = s.rows[i].id, s.rows[i].top-rowGap/2
	}
	at := slices.IndexFunc(s.rows, func(r dropRow) bool { return r.id == drag.id })
	stays := s.tier == drag.tier && at >= 0 && (i == at || i == at+1)
	return place, !stays
}

// dropTasks takes the tasks dragged over the list, once its rows are built
// (dropSections): it shows where the task would go with a line, and puts it
// there as it drops.
func (a *app) dropTasks(list ui.Element, p palette) {
	_, y, _ := list.PointerPosition()
	y += list.LayoutBounds().Y
	if drag, ok := ui.Drop[taskDrag](list); ok {
		place, moves := placeAt(a.dropSections, drag, y)
		if !moves {
			return
		}
		a.perform(a.store.Place(drag.id, drag.tier, place.tier, place.before))
		if a.selID == drag.id {
			a.selTier = place.tier
		}
		return
	}
	drag, ok := ui.DragOver[taskDrag](list)
	if !ok {
		return
	}
	place, moves := placeAt(a.dropSections, drag, y)
	if !moves {
		return
	}
	list.DrawOver(func(painter *ui.Painter, r ui.Rect) {
		// The copy under the pointer covers most of the line: the dots in
		// the margins beside the rows show where it is.
		painter.Fill(ui.Rect{X: r.X + inset, Y: place.line - 1, W: r.W - 2*inset, H: 2}, p.Ink, 1)
		for _, x := range []float32{r.X + 1, r.X + r.W - 1 - dropDot} {
			painter.Fill(ui.Rect{X: x, Y: place.line - dropDot/2, W: dropDot, H: dropDot}, p.Ink, dropDot/2)
		}
	})
}

// noteDropRow keeps where the row of an open task is, for dropTasks.
func (a *app) noteDropRow(row ui.Element, id uint64) {
	b := row.LayoutBounds()
	if len(a.dropSections) == 0 || b.H == 0 {
		return // new in this frame
	}
	s := &a.dropSections[len(a.dropSections)-1]
	s.rows = append(s.rows, dropRow{id, b.Y, b.Y + b.H})
	s.end = b.Y + b.H + rowGap/2
}

// noteDropSection starts a section whose rows, or empty state, are in rows.
func (a *app) noteDropSection(tier todo.Tier, section, rows ui.Element) {
	a.dropSections = append(a.dropSections, dropSection{tier: tier, top: section.LayoutBounds().Y, end: rows.LayoutBounds().Y})
}
