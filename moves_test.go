package main

import (
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func newMovesTester(t *testing.T, closeWindow func()) *ui.Tester {
	t.Helper()
	tt := ui.NewTester(func() { movesView(closeWindow) }, movesWidth, movesHeight)
	t.Cleanup(func() {
		checkSignals(t, tt)
		tt.Close()
	})
	return tt
}

func TestWorkoutReps(t *testing.T) {
	toes, heels, squeezes := workouts[0], workouts[1], workouts[2]
	if toes.total != 60 || heels.total != 0 || squeezes.total != 10 {
		t.Fatalf("reps = %d, %d and %d", toes.total, heels.total, squeezes.total)
	}
	for i := range toes.total {
		r := toes.rep(i)
		if one := r.left != r.right; one != (i >= 20 && i < 40) {
			t.Errorf("rep %d lifts left %v, right %v", i, r.left, r.right)
		}
	}
	for i, w := range workouts {
		// The body is back at rest before the next rep asks for it.
		if gap := w.every - w.hold; gap < 2*w.ramp {
			t.Errorf("workout %d leaves only %v between reps", i, gap)
		}
	}
	all := func(rep) bool { return true }
	first := squeezes.rep(0)
	for at, want := range map[time.Duration]float32{0: 0, first.at: 1, first.end(): 1, first.end() + time.Second: 0} {
		if got := squeezes.pose(at, all); got != want {
			t.Errorf("pose at %v = %v, want %v", at, got, want)
		}
	}
	if m, _ := squeezes.at(squeezes.length()); !m.over || m.count != 10 {
		t.Errorf("at its end the squeeze is at %+v", m)
	}
	// Two hours on, the heel raises still go on.
	if m, next := heels.at(heels.first + 2*time.Hour); m.over || !m.held || m.count != 7201 || next <= 2*time.Hour {
		t.Errorf("after two hours the heel raises are at %+v, next %v", m, next)
	}
}

func TestMovesFollowTheClock(t *testing.T) {
	tt := newMovesTester(t, func() {})
	texts := func(when string, want ...string) {
		t.Helper()
		for _, w := range want {
			if !tt.HasText(w) {
				t.Fatalf("%s: no %q in %q", when, w, tt.Texts())
			}
		}
	}
	texts("before the start", "准备", "0", "/ 60", "开始")
	tt.Key(0, ui.KeySpace)
	tt.Advance(3*toeBeat + 50*time.Millisecond)
	texts("at the first beat", "双脚齐勾", "1", "暂停")
	tt.Advance(20 * toeBeat)
	texts("in the second stage", "勾左脚", "21")
	tt.Advance(toeBeat)
	texts("a beat later", "勾右脚", "22")

	// Paused, it stays where it is.
	if err := tt.Click("暂停"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Minute)
	texts("paused", "22", "继续")
	tt.Key(0, ui.KeySpace)
	tt.Advance(38*toeBeat + time.Second)
	texts("at the end", "完成", "60", "再来一组")
	tt.Key(0, ui.KeySpace)
	texts("again", "准备", "0", "暂停")

	// The other exercise starts from its beginning, when the user says so.
	if err := tt.Click("缩肛"); err != nil {
		t.Fatal(err)
	}
	texts("the squeeze", "准备", "0", "/ 10", "开始")
	if err := tt.Click("开始"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(squeezeHold + 100*time.Millisecond)
	texts("squeezing", "收紧", "1")
	tt.Advance(squeezeHold)
	texts("relaxing", "放松", "1")

	// The heel raises show the time, and do not end by themselves.
	if err := tt.Click("踮脚跟"); err != nil {
		t.Fatal(err)
	}
	texts("the heel raises", "准备", "0:00", "开始")
	tt.Key(0, ui.KeySpace)
	tt.Advance(heelBeat*3 + 90*time.Second + 100*time.Millisecond)
	texts("raising the heels", "抬起脚跟", "1:31", "暂停")
}

func TestMovesFitTheWindowAndClose(t *testing.T) {
	closed := 0
	tt := newMovesTester(t, func() { closed++ })
	for locale, labels := range map[string][]string{
		"zh-Hans": {"关闭跟练", "勾脚尖", "踮脚跟", "缩肛", "开始"},
		"en":      {"Close the exercises", "Toes", "Heels", "Pelvic floor", "Start"},
	} {
		tt.SetLocale(locale)
		tt.Frame()
		for _, label := range labels {
			r, ok := tt.Find(label)
			if !ok {
				t.Fatalf("%s is missing", label)
			}
			// The close button's fill reaches 5 past the edge.
			if r.X < 0 || r.Y < 0 || r.X+r.W > movesWidth-edge+5 || r.Y+r.H > movesHeight-12 {
				t.Errorf("%s is clipped: %+v", label, r)
			}
		}
	}
	tt.Key(0, ui.KeyEscape)
	if closed != 1 {
		t.Fatalf("Escape closed the window %d times", closed)
	}
}

func TestMarkerStandsOut(t *testing.T) {
	for name, pair := range map[string][2]s.Color{
		"light": {markerLight, lightPalette.Paper}, "dark": {markerDark, darkPalette.Paper},
	} {
		if got := contrastRatio(pair[0], pair[1]); got < 3 {
			t.Errorf("%s marker contrast = %.2f, want 3 or more", name, got)
		}
	}
}

func TestBreakPromptOpensTheMoves(t *testing.T) {
	opened, open := 0, openMoves
	openMoves = func(*app) { opened++ }
	defer func() { openMoves = open }()
	a, _ := newPanelTestApp(t)
	defer a.pomodoro.Stop()
	a.pomodoro.Start(30)
	finishCountdown(a.pomodoro)
	tt := newPromptTester(t, a, float32(promptHeight("")))
	for locale, labels := range map[string][]string{
		"en": {"Skip", "Exercise", "Start break"}, "zh-Hans": {"跳过", "跟练", "开始休息"},
	} {
		tt.SetLocale(locale)
		tt.Frame()
		for _, label := range labels {
			if r, ok := tt.Find(label); !ok || r.X < 20 || r.X+r.W > promptWidth-20 {
				t.Errorf("%s does not fit: %+v, found %v", label, r, ok)
			}
		}
	}
	tt.SetLocale("zh-Hans")
	tt.Frame()
	if err := tt.Click("跟练"); err != nil {
		t.Fatal(err)
	}
	if phase := a.pomodoro.Snapshot().Phase; phase != phaseBreak || opened != 1 {
		t.Fatalf("phase = %v, exercises opened %d times", phase, opened)
	}
}
