package main

import (
	"slices"
	"strconv"

	"github.com/UncertaintyDeterminesYou4ndMe/hibi/locales"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/i18n"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// noteMaxLength keeps the user's own line in the reminders to two lines of
// the break prompt.
const noteMaxLength = 40

// settingsView replaces the task list while the settings are open. It is
// made as they open, from the settings as they are then. Each change applies
// and saves at once. Groups are 16 apart, split by a rule; the settings in a
// group are 12 apart.
func (a *app) settingsView() {
	set := a.autoSense
	autoStart, endOnAway := ui.NewSignal(set.AutoStart), ui.NewSignal(set.EndOnAway)
	sitReminder, activityAware := ui.NewSignal(set.SitReminder), ui.NewSignal(set.ActivityAware)
	away := ui.NewSignal(slices.Index(awayPresets, set.AwayMinutes))
	sit := ui.NewSignal(slices.Index(sitPresets, set.SitMinutes))
	// chosen is the settings as the controls have them.
	chosen := ui.NewMemo(func() autoSense {
		now := autoSense{
			AutoStart: autoStart.Get(), EndOnAway: endOnAway.Get(), AwayMinutes: set.AwayMinutes,
			SitReminder: sitReminder.Get(), SitMinutes: set.SitMinutes, ActivityAware: activityAware.Get(),
		}
		if i := away.Get(); i >= 0 {
			now.AwayMinutes = awayPresets[i]
		}
		if i := sit.Get(); i >= 0 {
			now.SitMinutes = sitPresets[i]
		}
		return now
	})
	ui.Watch(chosen.Get, func(now, _ autoSense) {
		if now != a.autoSense {
			a.setAutoSense(now)
		}
	})
	awayUnused := func() bool { return !chosen.Get().watchesAway() }

	ui.Column().Style(s.Padding(12, edge, edge, edge), s.Gap(16)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(control), s.Align(s.Center)).Children(func() {
			ui.Text(locales.Settings).Style(strongTitle)
			ui.Spacer()
			// Its icon, not its fill, on the edge, as the switches below.
			iconButton("xmark", icons.close, locales.CloseSettings).Style(s.MarginRight(-5)).
				OnClick(func() { a.view.showSettings.Set(false) })
		})
		settingGroup(locales.AutoSenseHeading, func() {
			settingSwitch(autoStart, locales.AutoStartTitle, func() string { return locales.AutoStartNote(breakMinutes) })
			settingSwitch(endOnAway, locales.EndOnAwayTitle, locales.EndOnAwayNote)
			settingChoice(away, awayPresets, awayUnused, locales.AwayLabel, func() string {
				switch {
				case awayUnused():
					return locales.AwayNoteUnused()
				case activityAware.Get():
					return locales.AwayNoteActivity()
				}
				return locales.AwayNote()
			})
		})
		rule()
		settingGroup(nil, func() {
			settingSwitch(sitReminder, locales.SitSettingTitle, locales.SitSettingNote)
			settingChoice(sit, sitPresets, func() bool { return !sitReminder.Get() }, locales.SitLabel, locales.SitStudy)
		})
		if activitySupported {
			rule()
			settingSwitch(activityAware, locales.ActivityTitle, locales.ActivityNote)
		}
		ui.Show(func() bool { now := chosen.Get(); return !now.watches() && !now.ActivityAware }, func() {
			ui.Text(locales.AllOffNote).Style(note)
		})
		rule()
		a.noteSetting()
		if loginSwitch {
			rule()
			settingGroup(locales.StartupHeading, a.loginSetting)
		}
		rule()
		settingGroup(locales.LanguageHeading, languageSetting)
	})
}

// noteSetting is the user's own line in the reminders.
func (a *app) noteSetting() {
	text := ui.NewSignal(a.reminderNote())
	ui.Column().Style(s.Gap(6)).Children(func() {
		ui.Text(locales.NoteTitle).Style(bodyText)
		ui.TextInputBase(text).MaxLength(noteMaxLength).Placeholder(locales.NotePlaceholder).
			OnChange(func() { a.saveNote(text.Peek()) }).Label(locales.NoteTitle).
			Style(bodyText, s.Width(s.Fill), s.Background(pal.Hover), s.Radius(radius), s.Padding(6, inset))
		ui.Text(locales.NoteNote).Style(note)
	})
}

// loginSetting opens Hibi at login. It shows what the system has: Task
// Manager can turn it off.
func (a *app) loginSetting() {
	open := ui.NewSignal(openAtLogin())
	settingSwitch(open, locales.OpenAtLoginTitle, locales.OpenAtLoginNote).OnChange(func() {
		if !a.setOpenAtLogin(open.Peek()) {
			open.Set(openAtLogin())
		}
	})
}

// openAtLogin asks the system; tests replace it.
var openAtLogin = func() bool { return mygo.App.OpenAtLogin() }

func languageSetting() {
	c := ui.Current()
	langs := mygo.App.Languages()
	names := make([]string, len(langs))
	for i, tag := range langs {
		names[i] = i18n.Autonym(tag)
	}
	shown := ui.NewSignal(-1)
	ui.Watch(c.Locale, func(tag, _ string) { shown.Set(slices.Index(langs, tag)) })
	ui.Row().Children(func() {
		ui.Segmented(shown, names...).Label(locales.LanguageHeading).
			OnChange(func() { mygo.App.SetLocale(langs[shown.Peek()]) }) // kept for the next launches
	})
}

// settingGroup is settings that belong together, under a heading or none.
func settingGroup(title func() string, settings func()) {
	ui.Column().Style(s.Gap(12)).Children(func() {
		if title != nil {
			ui.Text(title).Style(heading)
		}
		settings()
	})
}

// settingSwitch is a setting's title and switch on one line, its note below.
// It returns the switch.
func settingSwitch(on *ui.Signal[bool], title, says func() string) (sw ui.Element) {
	ui.Column().Style(s.Gap(4)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Align(s.Center)).Children(func() {
			ui.Text(title).Style(bodyText, s.Grow(1), s.Shrink(1), s.MinWidth(0))
			sw = ui.Switch(on, "").Label(title)
		})
		ui.Text(says).Style(note)
	})
	return sw
}

// settingChoice is a setting's title over its choices of minutes, its note
// below.
func settingChoice(chosen *ui.Signal[int], minutes []int, off func() bool, title, says func() string) {
	labels := make([]string, len(minutes))
	for i, m := range minutes {
		labels[i] = strconv.Itoa(m)
	}
	ui.Column().Style(s.Gap(6)).Children(func() {
		ui.Text(title).Style(bodyText)
		ui.Row().Children(func() { // the track only as wide as its segments
			ui.Segmented(chosen, labels...).Label(title).Disabled(off)
		})
		ui.Text(says).Style(note)
	})
}
