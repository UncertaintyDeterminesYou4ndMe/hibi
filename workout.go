package main

import (
	"fmt"
	"math"
	"strconv"
	"time"

	"github.com/UncertaintyDeterminesYou4ndMe/hibi/locales"
)

// rep is one movement of a workout: it starts at, and is held for hold.
type rep struct {
	at, hold time.Duration
	// left and right are the feet that lift. The squeeze has neither.
	left, right bool
}

func (r rep) end() time.Duration { return r.at + r.hold }

// exercise is what a workout moves.
type exercise int

const (
	toeRaise exercise = iota
	heelRaise
	squeeze
)

// workout is an exercise to follow at the desk: its reps come along a lane
// toward a ring, and the user moves as each one enters it. Hibi cannot see
// the feet or the pelvic floor, so it keeps the rhythm and judges nothing.
type workout struct {
	exercise  exercise
	name, how func() string
	// The reps start at first and come every so often, each held for hold.
	first, every, hold time.Duration
	// total is how many reps there are, 0 for no end.
	total int
	// speed is how fast the reps come along the lane, in DIPs a second.
	speed float32
	// ramp is how long the body takes to reach a rep's pose and to leave it.
	ramp time.Duration
}

const (
	// toeBeat is 75 beats a minute.
	toeBeat = 800 * time.Millisecond
	// toeStage is the reps of each of the toe raises' three stages: both
	// feet, one after the other, and both again.
	toeStage = 20
	// heelBeat is the 60 beats a minute of Elek et al. 2025, whose heel
	// raises went on for two hours: they have no end here.
	heelBeat = time.Second
	// The squeeze as NIDDK suggests to start with it: hold for 3 seconds,
	// relax for 3, 10 to 15 times, three times a day.
	squeezeHold = 3 * time.Second
	squeezeReps = 10
)

var workouts = []*workout{
	{
		exercise: toeRaise, name: locales.MovesToes, how: locales.MovesToesHow,
		first: 3 * toeBeat, every: toeBeat, hold: toeBeat * 2 / 5, total: 3 * toeStage,
		speed: 100, ramp: 120 * time.Millisecond,
	},
	{
		exercise: heelRaise, name: locales.MovesHeels, how: locales.MovesHeelsHow,
		first: 3 * heelBeat, every: heelBeat, hold: heelBeat * 2 / 5,
		speed: 80, ramp: 200 * time.Millisecond,
	},
	{
		exercise: squeeze, name: locales.MovesSqueeze, how: locales.MovesSqueezeHow,
		first: squeezeHold, every: 2 * squeezeHold, hold: squeezeHold, total: squeezeReps,
		speed: 30, ramp: 300 * time.Millisecond,
	},
}

// has tells whether there is a rep i, counted from 0.
func (w *workout) has(i int) bool { return i >= 0 && (w.total == 0 || i < w.total) }

func (w *workout) rep(i int) rep {
	r := rep{at: w.first + time.Duration(i)*w.every, hold: w.hold}
	switch w.exercise {
	case toeRaise:
		alternate := i/toeStage == 1
		r.left, r.right = !alternate || i%2 == 0, !alternate || i%2 == 1
	case heelRaise:
		r.left, r.right = true, true
	}
	return r
}

// last is the rep that started last by t, or -1 before the first.
func (w *workout) last(t time.Duration) int {
	if t < w.first {
		return -1
	}
	i := int((t - w.first) / w.every)
	if w.total > 0 {
		i = min(i, w.total-1)
	}
	return i
}

// length is when the last rep of a workout that ends has been let go.
func (w *workout) length() time.Duration { return w.rep(w.total - 1).end() }

// moment is where a workout is at a time.
type moment struct {
	// count is the reps started.
	count int
	// held tells whether the last of them is still held.
	held, over bool
}

// at is where the workout is after t, and when that changes next.
func (w *workout) at(t time.Duration) (m moment, next time.Duration) {
	i := w.last(t)
	m.count = i + 1
	switch {
	case i >= 0 && t < w.rep(i).end():
		m.held = true
		return m, w.rep(i).end()
	case w.has(i + 1):
		return m, w.rep(i + 1).at
	}
	m.over = true
	return m, 0
}

// cue is what to do at m: the rep that is held, or else the next one.
func (w *workout) cue(m moment) string {
	switch {
	case m.over:
		return locales.MovesDone()
	case w.exercise == squeeze && m.held:
		return locales.MovesHold()
	case m.count == 0:
		return locales.MovesReady()
	case w.exercise == squeeze:
		return locales.MovesRelax()
	case w.exercise == heelRaise:
		return locales.MovesHeelsUp()
	}
	i := m.count
	if m.held {
		i--
	}
	switch r := w.rep(i); {
	case r.left && r.right:
		return locales.MovesBothFeet()
	case r.left:
		return locales.MovesLeftFoot()
	}
	return locales.MovesRightFoot()
}

// progress is how far the workout is at m, and out of what: the reps, or the
// time where there is no end.
func (w *workout) progress(m moment) (done, of string) {
	if w.total == 0 {
		seconds := int(time.Duration(m.count) * w.every / time.Second)
		return fmt.Sprintf("%d:%02d", seconds/60, seconds%60), ""
	}
	return strconv.Itoa(m.count), "/ " + strconv.Itoa(w.total)
}

// pose is how far the body is in a rep of those that count, from 0 at rest
// to 1. It is there as the rep starts, and leaves once the rep ends.
func (w *workout) pose(t time.Duration, counts func(rep) bool) float32 {
	most := 0.0
	near := w.last(t)
	for i := near - 1; i <= near+1; i++ {
		if !w.has(i) {
			continue
		}
		r := w.rep(i)
		if !counts(r) || t <= r.at-w.ramp || t >= r.end()+w.ramp {
			continue
		}
		in := float64(t-(r.at-w.ramp)) / float64(w.ramp)
		out := float64(r.end()+w.ramp-t) / float64(w.ramp)
		most = max(most, min(in, out, 1))
	}
	return float32((1 - math.Cos(math.Pi*most)) / 2) // eased at both ends
}
