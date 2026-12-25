package todo

import (
	"errors"
	"slices"
	"strings"
	"sync"
	"time"
)

// Store serializes all mutations and file access. Callbacks run after the
// store lock is released, so a UI can safely request another snapshot.
type Store struct {
	mu       sync.RWMutex
	path     string
	data     Data
	onChange func()
	now      func() time.Time
}

func OpenStore(path string) (*Store, error) {
	return openStore(path, time.Now)
}

func openStore(path string, now func() time.Time) (*Store, error) {
	data, err := LoadWithRollover(path, now())
	if err != nil {
		return nil, err
	}
	return &Store{path: path, data: data, now: now}, nil
}

func (s *Store) Path() string { return s.path }

func (s *Store) SetOnChange(fn func()) {
	s.mu.Lock()
	s.onChange = fn
	s.mu.Unlock()
}

func (s *Store) Snapshot() Data {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.data.Clone()
}

func (s *Store) changed() {
	s.mu.RLock()
	fn := s.onChange
	s.mu.RUnlock()
	if fn != nil {
		fn()
	}
}

func (s *Store) mutate(fn func(*Data)) error {
	s.mu.Lock()
	before := s.data.Clone()
	fn(&s.data)
	err := Save(s.data, s.path)
	if err != nil {
		s.data = before
	}
	s.mu.Unlock()
	if err == nil {
		s.changed()
	}
	return err
}

// Reload ignores watcher echoes that contain no actual content change.
func (s *Store) Reload() error {
	fresh, err := LoadWithRollover(s.path, s.now())
	if err != nil {
		return err
	}
	s.mu.Lock()
	changed := !fresh.SameContent(s.data)
	if changed {
		fresh.keepIDs(s.data)
		s.data = fresh
	}
	s.mu.Unlock()
	if changed {
		s.changed()
	}
	return nil
}

// ErrEmptyText is the error of a task without text.
var ErrEmptyText = errors.New("todo: empty task text")

func (s *Store) Add(raw string, tier Tier) error {
	item, ok := ParseInput(raw)
	if !ok {
		return ErrEmptyText
	}
	return s.mutate(func(data *Data) {
		items := data.Items(tier)
		*items = insertByQuadrant(*items, item)
	})
}

func (s *Store) Toggle(id uint64, tier Tier) error {
	return s.mutate(func(data *Data) {
		items := data.Items(tier)
		for i := range *items {
			if (*items)[i].ID == id {
				(*items)[i].Done = !(*items)[i].Done
				return
			}
		}
	})
}

// Deleted is a task Delete took out, and where it was: Restore puts it
// back. Index is -1 when there was no such task.
type Deleted struct {
	Item  Item
	Tier  Tier
	Index int
}

func (s *Store) Delete(id uint64, tier Tier) (Deleted, error) {
	deleted := Deleted{Tier: tier, Index: -1}
	err := s.mutate(func(data *Data) {
		items := data.Items(tier)
		i := slices.IndexFunc(*items, func(item Item) bool { return item.ID == id })
		if i < 0 {
			return
		}
		deleted.Item, deleted.Index = (*items)[i], i
		*items = slices.Delete(*items, i, i+1)
	})
	if err != nil {
		return Deleted{Tier: tier, Index: -1}, err
	}
	return deleted, nil
}

// Restore puts a deleted task back at its place in its tier, or last
// when the tier has fewer tasks now.
func (s *Store) Restore(deleted Deleted) error {
	if deleted.Index < 0 {
		return nil
	}
	return s.mutate(func(data *Data) {
		items := data.Items(deleted.Tier)
		*items = slices.Insert(*items, min(deleted.Index, len(*items)), deleted.Item)
	})
}

func (s *Store) SetQuadrant(id uint64, quadrant Quadrant, tier Tier) error {
	return s.mutate(func(data *Data) {
		items := data.Items(tier)
		for i := range *items {
			if (*items)[i].ID == id {
				*items = requadrant(*items, i, quadrant)
				return
			}
		}
	})
}

func (s *Store) Move(id uint64, from, to Tier) error {
	if from == to {
		return nil
	}
	return s.mutate(func(data *Data) {
		source := data.Items(from)
		for i, item := range *source {
			if item.ID == id {
				*source = slices.Delete(*source, i, i+1)
				target := data.Items(to)
				*target = insertByQuadrant(*target, item)
				return
			}
		}
	})
}

// Place moves a task before the task with ID before, in tier to, or to the
// end of the tier when before is 0: where the user dropped it.
func (s *Store) Place(id uint64, from, to Tier, before uint64) error {
	if id == before {
		return nil
	}
	data := s.Snapshot()
	has := func(tier Tier, id uint64) bool {
		return slices.ContainsFunc(*data.Items(tier), func(item Item) bool { return item.ID == id })
	}
	if !has(from, id) || before != 0 && !has(to, before) {
		return nil // an edit of the file while it was dragged took one away
	}
	return s.mutate(func(data *Data) {
		source := data.Items(from)
		i := slices.IndexFunc(*source, func(item Item) bool { return item.ID == id })
		if i < 0 {
			return
		}
		item := (*source)[i]
		*source = slices.Delete(*source, i, i+1)
		target := data.Items(to)
		j := slices.IndexFunc(*target, func(item Item) bool { return item.ID == before })
		if j < 0 {
			j = len(*target)
		}
		*target = slices.Insert(*target, j, item)
	})
}

// UpdateText preserves completion and existing focus minutes. An explicit
// duration marker, including ⏱0m, overrides the accumulated value.
func (s *Store) UpdateText(id uint64, raw string, tier Tier) (bool, error) {
	item, ok := ParseInput(raw)
	if !ok {
		return false, nil
	}
	_, suffixes := StripSuffixMarkers(strings.TrimSpace(raw))
	changed := false
	err := s.mutate(func(data *Data) {
		items := data.Items(tier)
		for i := range *items {
			if (*items)[i].ID != id {
				continue
			}
			(*items)[i].Text = item.Text
			(*items)[i].Tags = item.Tags
			if suffixes.HasFocusMinutes {
				(*items)[i].FocusMinutes = suffixes.FocusMinutes
			}
			*items = requadrant(*items, i, item.Quadrant)
			changed = true
			return
		}
	})
	return changed, err
}

// CreditFocusMinutes adds minutes to the task that was timed. It finds the
// task by ID, in whatever tier it is now, as the user may have moved or
// renamed it meanwhile. An external edit that renames a task gives it a new
// ID: then it takes the first task with the same text, from tier first.
func (s *Store) CreditFocusMinutes(id uint64, text string, tier Tier, minutes int) error {
	if minutes <= 0 {
		return nil
	}
	return s.mutate(func(data *Data) {
		for _, t := range []Tier{Today, ThreeDay, Week} {
			items := *data.Items(t)
			if i := slices.IndexFunc(items, func(item Item) bool { return item.ID == id }); i >= 0 {
				items[i].FocusMinutes += minutes
				return
			}
		}
		for _, t := range []Tier{tier, Today, ThreeDay, Week} {
			items := data.Items(t)
			if slices.ContainsFunc(*items, func(item Item) bool { return item.Text == text }) {
				*items = ApplyCredit(*items, text, minutes)
				return
			}
		}
	})
}

// FilteredItems returns a display-ready copy, in the order of Sorted. An
// empty tag disables filtering.
func FilteredItems(data Data, tier Tier, tag string) []Item {
	items := *data.Items(tier)
	filtered := make([]Item, 0, len(items))
	for _, item := range items {
		if tag == "" || slices.Contains(item.Tags, tag) {
			filtered = append(filtered, item)
		}
	}
	return Sorted(filtered)
}

func TodayCounts(data Data, tag string) (remaining, completed, total int) {
	for _, item := range data.TodayItems {
		if tag != "" && !slices.Contains(item.Tags, tag) {
			continue
		}
		total++
		if item.Done {
			completed++
		} else {
			remaining++
		}
	}
	return
}
