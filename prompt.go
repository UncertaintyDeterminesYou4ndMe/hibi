package main

import (
	"github.com/UncertaintyDeterminesYou4ndMe/hibi/locales"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// promptBackground is the break prompt window's color before its first
// frame: the palette's paper, light and dark.
const promptBackground = "light-dark(#F9F9F9, #2C2C2E)"

const promptWidth = 320

// promptHeight is the break prompt's height: taller with the user's note.
func promptHeight(note string) int {
	if note == "" {
		return 280
	}
	return 324
}

// breakPromptView is made anew for each break that is due, and says how the
// focus before it went.
func (a *app) breakPromptView() {
	applyTheme()
	timer := a.pomodoro.Snapshot()
	streak := timer.StreakSeconds / 60
	advice := max(streak, timer.SessionFocusMinutes)
	_, hamster := breakAdvice(advice)
	middle := s.TextAlign(s.Center)
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(16, 20), s.Background(pal.Paper)).Children(func() {
		ui.Column().Style(s.Grow(1), centered, s.Gap(4)).Children(func() {
			ui.Image(hamster).Fit(ui.Contain).Style(s.Width(56), s.Height(56))
			ui.Text(locales.PromptTitle).Style(s.FontSize(16), s.FontWeight(s.Semibold), s.TextColor(pal.Ink), s.Padding(4, 0, 0, 0))
			ui.Text(func() string { return locales.PromptDone(timer.SessionFocusMinutes) }).Style(bodyText, s.TextColor(pal.Muted))
			// A break skipped since the last rest: say how long it has been.
			if streak > timer.SessionFocusMinutes {
				ui.Text(func() string { return locales.PromptStreak(streak) }).Style(bodyText, s.FontWeight(s.Semibold), middle)
			}
			ui.Text(func() string { tip, _ := breakAdvice(advice); return tip }).Style(titleText, middle, s.Padding(8, 0, 0, 0))
			if own := a.reminderNote(); own != "" {
				ui.Text(own).Style(strongTitle, middle, s.MaxLines(2))
			}
			ui.Text(func() string { return locales.PromptRest(breakMinutes) }).Style(note)
		})
		// The main action last, filled; skipping and the desk exercises, for
		// who cannot get up now, beside it, quieter.
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Padding(12, 0, 0, 0)).Children(func() {
			half := s.Of(s.Grow(1), s.Basis(0), s.Padding(0, 6)) // "Start break" on one line
			labelButton(locales.Skip, secondary).Tooltip(locales.SkipBreak).OnClick(a.pomodoro.Skip).Style(half)
			labelButton(locales.MovesShort, secondary).Tooltip(locales.BreakWithMoves).OnClick(func() {
				a.pomodoro.StartBreak() // closes the prompt
				openMoves(a)
			}).Style(half)
			labelButton(locales.StartBreak, primary).OnClick(a.pomodoro.StartBreak).Style(half)
		})
	})
}

// breakAdvice suggests what to do in the break after minutes of focus in
// a row, and the hamster that shows it: the longer the user sat, the more
// the body needs.
func breakAdvice(minutes int) (string, *ui.Bitmap) {
	switch {
	case minutes < 45:
		return locales.TipShort(), hamsterDrink
	case minutes < 90:
		return locales.TipMedium(), hamsterEyes
	case minutes < 150:
		return locales.TipLong(), hamsterStretch
	}
	return locales.TipVeryLong(), hamsterStretch
}
