package main

import (
	"math"
	"time"

	"github.com/UncertaintyDeterminesYou4ndMe/hibi/locales"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	movesWidth  = 320
	movesHeight = 412
	stageHeight = 128
	laneHeight  = 40
	lanesHeight = 2*laneHeight + 4
	// ringAt is the center of a lane's ring from the lane's left.
	ringAt     = 28
	ringRadius = 14
	beadRadius = 9
	// movesFrameRate is enough for beads this slow, and spares the battery:
	// the heel raises may go on for hours beside the user's work.
	movesFrameRate = 30
)

// marker is the orange of the hamster drawings, darker on the light paper
// for contrast. It is for graphics only, as Deep and Faint are.
var marker = s.LightDark(markerLight, markerDark)

var markerLight, markerDark = s.Hex("#D5650F"), s.Hex("#F5842B")

// openMoves is app.openMoves; tests replace it.
var openMoves = (*app).openMoves

// openMoves shows the window of the desk exercises. It stays above other
// windows, so that the user can read on while following. Main thread only.
//
// An open panel closes first, and panelHidden then shows the window: the
// panel hides a moment after Close, and would take the keyboard from a window
// that shows before.
func (a *app) openMoves() {
	if panel := a.currentPanel(); panel != nil && panel.IsVisible() {
		a.movesDue = true
		panel.Close()
		return
	}
	a.showMoves()
}

func (a *app) showMoves() {
	a.panelMu.RLock()
	moves := a.moves
	a.panelMu.RUnlock()
	mygo.App.Show() // a hidden app shows no window
	if moves == nil {
		moves = a.newMoves()
	}
	moves.Show()
	moves.Focus()
}

func (a *app) newMoves() *mygo.Window {
	var moves *mygo.Window
	moves = mygo.NewWindow(mygo.WindowOptions{
		Title: locales.Moves(), Width: movesWidth, Height: movesHeight,
		DisableResize: true, DisableMinimize: true, DisableMaximize: true, DisableFullScreen: true,
		AlwaysOnTop: true, SkipTaskbar: true, Panel: true, Frameless: true, CornerRadius: 12,
		BackgroundColor: promptBackground,
		Content:         ui.View(func() { movesView(func() { moves.Close() }) }),
	})
	a.panelMu.Lock()
	a.moves = moves
	a.panelMu.Unlock()
	moves.OnClosed(func() {
		a.panelMu.Lock()
		if a.moves == moves {
			a.moves = nil
		}
		a.panelMu.Unlock()
		a.giveKeyboardBack()
	})
	return moves
}

// movesClock is the time into a workout: it stands while paused.
type movesClock struct {
	since   time.Time // zero while it stands
	elapsed time.Duration
}

func (c movesClock) at(now time.Time) time.Duration {
	if c.since.IsZero() {
		return c.elapsed
	}
	return c.elapsed + now.Sub(c.since)
}

// movesView is the window of the desk exercises. The texts change with the
// workout's moments; the drawings follow the clock frame by frame.
func movesView(closeWindow func()) {
	applyTheme()
	c := ui.Current()
	chosen := ui.NewSignal(0)
	running := ui.NewSignal(false)
	now := ui.NewSignal(moment{})
	clock := movesClock{}
	cancel := func() {}
	var stage, lanes ui.Element
	current := func() *workout { return workouts[max(chosen.Get(), 0)] }
	playing := func() *workout { return workouts[max(chosen.Peek(), 0)] }

	// follow brings the texts to the clock, and comes back at their next
	// change.
	var follow func()
	follow = func() {
		cancel()
		t := clock.at(c.Now())
		m, next := playing().at(t)
		now.Set(m)
		if m.over {
			clock = movesClock{elapsed: playing().length()}
			running.Set(false)
		} else if running.Peek() {
			cancel = c.After(next-t, follow)
		}
		stage.Repaint()
		lanes.Repaint()
	}
	reset := func() {
		clock = movesClock{}
		running.Set(false)
		follow()
	}
	toggle := func() {
		if now.Peek().over {
			reset()
		}
		if running.Peek() {
			clock = movesClock{elapsed: clock.at(c.Now())}
		} else {
			clock.since = c.Now()
		}
		running.Set(!running.Peek())
		follow()
	}
	ui.OnCleanup(func() { cancel() })
	ui.Shortcut(0, ui.KeySpace, toggle)
	ui.Shortcut(0, ui.KeyEscape, closeWindow)

	drawn := func(draw func(p *ui.Painter, r ui.Rect, w *workout, t time.Duration)) func(*ui.Painter, ui.Rect) {
		return func(p *ui.Painter, r ui.Rect) {
			draw(p, r, playing(), clock.at(p.Now()))
			if running.Peek() {
				p.AnimationFrameRate(movesFrameRate)
			}
		}
	}

	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(12, edge, edge, edge), s.Gap(10), s.Background(pal.Paper)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(28), s.Align(s.Center)).DragWindow().Children(func() {
			names := make([]string, len(workouts))
			for i, w := range workouts {
				names[i] = w.name()
			}
			ui.Segmented(chosen, names...).Label(locales.Moves).OnChange(reset).
				// Space starts the exercise just chosen, too: it would
				// choose it again.
				OnKey(func(k ui.KeyEvent) bool {
					if k.Key != ui.KeySpace || k.Mods != 0 {
						return false
					}
					toggle()
					return true
				})
			ui.Spacer()
			iconButton("xmark", icons.close, locales.MovesClose).Style(s.MarginRight(-5)).OnClick(closeWindow)
		})
		ui.Box().Ref(&stage).Style(s.Width(s.Fill), s.Height(stageHeight), s.NoShrink(true)).Draw(drawn(drawStage))
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Baseline), s.Gap(4)).Children(func() {
			ui.Text(func() string { return current().cue(now.Get()) }).Style(s.FontSize(18), s.FontWeight(s.Semibold), s.TextColor(pal.Ink))
			ui.Spacer()
			ui.Text(func() string { done, _ := current().progress(now.Get()); return done }).
				Style(s.Font(monoFont), s.FontSize(18), s.FontWeight(s.Semibold), s.TextColor(pal.Ink))
			ui.Show(func() bool { return current().total > 0 }, func() {
				ui.Text(func() string { _, of := current().progress(now.Get()); return of }).Style(monoNote)
			})
		})
		ui.Box().Ref(&lanes).Style(s.Width(s.Fill), s.Height(lanesHeight), s.NoShrink(true)).Draw(drawn(drawLanes))
		ui.Text(func() string { return current().how() }).Style(note, s.Grow(1))
		labelButton(func() string {
			switch {
			case running.Get():
				return locales.Pause()
			case now.Get().over:
				return locales.MovesAgain()
			case now.Get().count > 0:
				return locales.Resume()
			}
			return locales.Start()
		}, primary).OnClick(toggle).AutoFocus().Style(s.Width(s.Fill), s.NoShrink(true))
	})
}

// drawLanes draws the reps on their way to the ring: a lane for each foot,
// a bead a rep; or one lane where both feet always move together, and for the
// squeeze, with a bar as long as the hold.
func drawLanes(p *ui.Painter, r ui.Rect, w *workout, t time.Duration) {
	if w.exercise != toeRaise {
		mark := locales.MovesHoldMark()
		if w.exercise == heelRaise {
			mark = locales.MovesHeelsMark()
		}
		lane := ui.Rect{X: r.X, Y: r.Y + (r.H-laneHeight)/2, W: r.W, H: laneHeight}
		drawLane(p, lane, w, t, marker, mark, func(rep) bool { return true })
		return
	}
	left := ui.Rect{X: r.X, Y: r.Y, W: r.W, H: laneHeight}
	right := left
	right.Y = r.Y + r.H - laneHeight
	drawLane(p, left, w, t, pal.Deep, locales.MovesLeftMark(), func(r rep) bool { return r.left })
	drawLane(p, right, w, t, marker, locales.MovesRightMark(), func(r rep) bool { return r.right })
}

func drawLane(p *ui.Painter, lane ui.Rect, w *workout, t time.Duration, color s.Color, mark string, counts func(rep) bool) {
	p.Fill(lane, pal.Hover, radius)
	x, y := lane.X+ringAt, lane.Y+lane.H/2
	where := func(at time.Duration) float32 { return x + float32((at-t).Seconds())*w.speed }
	held := false
	p.Clip(lane, radius, func() {
		for i := max(w.last(t), 0); w.has(i); i++ {
			rep := w.rep(i)
			if where(rep.at)-beadRadius > lane.X+lane.W {
				break
			}
			if !counts(rep) {
				continue
			}
			held = held || t >= rep.at && t < rep.end()
			from, to := where(rep.at), where(rep.end())
			if w.exercise != squeeze {
				to = from
			}
			from = max(from, x) // what is past the ring's center is done
			if to < x {
				continue
			}
			p.Fill(ui.Rect{X: from - beadRadius, Y: y - beadRadius, W: to - from + 2*beadRadius, H: 2 * beadRadius}, color, beadRadius)
		}
	})
	ring := func(r float32) ui.Rect { return ui.Rect{X: x - r, Y: y - r, W: 2 * r, H: 2 * r} }
	fill, text := pal.Paper, color
	if held {
		fill, text = color, pal.Paper
		p.Border(ring(ringRadius+3), color.Alpha(0.35), 3, ringRadius+3)
	}
	p.Fill(ring(ringRadius), fill, ringRadius)
	p.Border(ring(ringRadius), color, 2, ringRadius)
	label := p.ShapeText(mark, s.Of(s.FontSize(textSmall), s.FontWeight(s.Semibold)), 0)
	p.Text(label, x-label.Width/2, y-label.Height/2, text)
}

// The hamster at its desk, seen from its right, in the box of stageWidth by
// stageHeight. Its feet are drawn apart, since they move.
const stageWidth = 288

var (
	stageChair  = ui.MustParsePath("M62 40C58 54 60 68 66 80H108M86 80V112M70 115H102")
	stageDesk   = ui.MustParsePath("M146 66H264M182 66V115M254 66V115")
	stageLaptop = ui.MustParsePath("M200 62H234M230 62L240 36")
	stageMug    = ui.MustParsePath("M163 50V62H174V50ZM174 53C179 53 179 59 174 59")
	stageSteam  = ui.MustParsePath("M166 45C164 42 168 40 166 37M171 45C169 42 173 40 171 37")
	stageFloor  = ui.MustParsePath("M36 117H276")

	hamsterHead = ui.MustParsePath("M76 20C72 10 80 4 87 11C95 8 104 8 111 11C117 3 126 9 122 19C126 26 127 33 126 38C133 42 131 51 122 51C108 55 90 55 80 51C70 46 70 30 76 20")
	hamsterBody = ui.MustParsePath("M80 53C74 62 72 72 75 79M112 54C115 58 116 62 116 66")
	hamsterArm  = ui.MustParsePath("M100 60C108 68 122 66 150 63")
	hamsterNose = ui.MustParsePath("M121 40C123 41 125 41 126 39")
	eyesOpen    = ui.MustParsePath("M101 31V37M116 31V37")
	eyesShut    = ui.MustParsePath("M97 35C99 31 103 31 105 35M112 35C114 31 118 31 120 35")
	squeezeSign = ui.MustParsePath("M95 76V63M90 68L95 63L100 68")
)

func drawStage(p *ui.Painter, r ui.Rect, w *workout, t time.Duration) {
	both := w.pose(t, func(rep) bool { return true })
	var left, right, heels, held float32
	switch w.exercise {
	case toeRaise:
		left = w.pose(t, func(r rep) bool { return r.left })
		right = w.pose(t, func(r rep) bool { return r.right })
	case heelRaise:
		heels = both
	case squeeze:
		held = both
	}
	p.Transform(ui.Matrix{A: 1, D: 1, X: r.X + (r.W-stageWidth)/2, Y: r.Y}, func() {
		p.StrokePath(stageFloor, 1.5, pal.Line)
		for _, thing := range []*ui.Path{stageChair, stageDesk, stageLaptop, stageMug} {
			p.StrokePath(thing, 2.5, pal.Faint)
		}
		p.StrokePath(stageSteam, 1.5, pal.Faint)
		drawLeg(p, 14, left, heels, pal.Deep)
		drawLeg(p, 0, right, heels, marker)
		// A squeeze lifts it a little in its chair.
		p.Transform(ui.Matrix{A: 1, D: 1, Y: -2.5 * held}, func() {
			for _, part := range []*ui.Path{hamsterHead, hamsterBody, hamsterArm, hamsterNose} {
				p.StrokePath(part, 3, marker)
			}
			eyes := eyesOpen
			if both > 0.5 {
				eyes = eyesShut
			}
			p.StrokePath(eyes, 2.5, marker)
			if held > 0 {
				p.StrokePath(squeezeSign, 2.5, marker.Alpha(held))
			}
		})
	})
}

// drawLeg draws a leg ahead of the hip by dx. toes raises the toes over the
// heel, which stays on the floor; heels raises the heel, and the knee with
// it, over the ball of the foot.
func drawLeg(p *ui.Painter, dx, toes, heels float32, color s.Color) {
	const kneeY, floorY, foot = 79, 112, 22
	turned := func(degrees float32) (along, up float32) {
		sin, cos := math.Sincos(float64(degrees) * math.Pi / 180)
		return foot * float32(cos), foot * float32(sin)
	}
	heelX, heelY := 122+dx, float32(floorY)
	along, up := turned(32 * toes)
	toeX, toeY := heelX+along, heelY-up
	if heels > 0 {
		along, up = turned(30 * heels)
		heelX, heelY = toeX-along, toeY-up
	}
	knee := kneeY - (floorY - heelY)
	leg := (&ui.Path{}).MoveTo(80, kneeY).LineTo(heelX-6, knee).QuadTo(heelX, knee, heelX, knee+6).LineTo(heelX, heelY)
	p.StrokePath(leg, 3, color)
	p.StrokePath((&ui.Path{}).MoveTo(heelX, heelY).LineTo(toeX, toeY), 5, color)
}
