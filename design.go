package main

import (
	"runtime"
	"time"

	"github.com/egoist/mygo/plugins/sfsymbols"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const panelWidth = 340

// The panel's layout, in DIPs, on a 4-point grid. Text and icons start
// edge in from the panel's sides. The fills of rows, fields and buttons
// reach inset in from the sides, so the text inside them keeps the edge.
const (
	edge  = 16
	inset = 8
	// rowHeight is the height of a task row and of the quick-add field,
	// which reads as the next row.
	rowHeight = 34
	// rowGap is the space between two rows of a section.
	rowGap = 2
	// control is the side of an icon button, and the height of the
	// header's timer and tag controls.
	control = 24
	// Corner radii: rows, fields and controls; and the buttons inside
	// them, by inner = outer - padding, never below 4.
	radius      = 6
	innerRadius = 4
)

// The type scale: titles and task text, settings and prompt text, and
// everything secondary (dates, tags, notes, section headings).
const (
	textTitle = 13
	textBody  = 12
	textSmall = 11
)

// palette holds the panel's colors. Text uses only Ink and Muted; both
// stay at 4.5:1 or more against every background the panel can show
// (Paper, the system's material, and the washes over either). Deep and
// Faint are for graphics only and stay at 3:1 or more. design_test.go
// checks it.
//
// Hover, Selected and Line are Ink laid thin over whatever is behind
// them, as WinUI's subtle fills are: over the system's material an opaque
// gray would sit on it as a patch of another color.
type palette struct {
	Ink, Paper, Surface, Soft s.Color
	Deep, Muted, Faint        s.Color
	Hover, Selected, Line     s.Color
	// On fills a switch that is on, under its white knob: Ink in the
	// light, a gray in the dark, where an Ink track would hide the knob.
	On s.Color
}

// The paper is the background of WinUI's flyouts (the fallback of their
// Acrylic): the panel matches the system's own flyouts on Windows, and
// a macOS window in the break prompt.
var lightPalette = palette{
	Ink: s.Hex("#0E0E10"), Paper: s.Hex("#F9F9F9"), Surface: s.Hex("#F0F0F1"), Soft: s.Hex("#E4E4E6"),
	Deep: s.Hex("#333337"), Muted: s.Hex("#56565B"), Faint: s.Hex("#737378"),
	Hover: s.Hex("#0E0E10").Alpha(0.045), Selected: s.Hex("#0E0E10").Alpha(0.08), Line: s.Hex("#0E0E10").Alpha(0.09),
	On: s.Hex("#0E0E10"),
}

var darkPalette = palette{
	Ink: s.Hex("#F4F4F5"), Paper: s.Hex("#2C2C2E"), Surface: s.Hex("#3A3A3C"), Soft: s.Hex("#464648"),
	Deep: s.Hex("#DCDCE0"), Muted: s.Hex("#C4C4C9"), Faint: s.Hex("#9E9EA3"),
	Hover: s.Hex("#F4F4F5").Alpha(0.06), Selected: s.Hex("#F4F4F5").Alpha(0.10), Line: s.Hex("#F4F4F5").Alpha(0.10),
	On: s.Hex("#8E8E93"),
}

// pal is the palette the views use: each color shows as the light or the
// dark one, as the window's theme is.
var pal = palette{
	Ink:      s.LightDark(lightPalette.Ink, darkPalette.Ink),
	Paper:    s.LightDark(lightPalette.Paper, darkPalette.Paper),
	Surface:  s.LightDark(lightPalette.Surface, darkPalette.Surface),
	Soft:     s.LightDark(lightPalette.Soft, darkPalette.Soft),
	Deep:     s.LightDark(lightPalette.Deep, darkPalette.Deep),
	Muted:    s.LightDark(lightPalette.Muted, darkPalette.Muted),
	Faint:    s.LightDark(lightPalette.Faint, darkPalette.Faint),
	Hover:    s.LightDark(lightPalette.Hover, darkPalette.Hover),
	Selected: s.LightDark(lightPalette.Selected, darkPalette.Selected),
	Line:     s.LightDark(lightPalette.Line, darkPalette.Line),
	On:       s.LightDark(lightPalette.On, darkPalette.On),
}

// theme is base in the colors of p, for MyGo's own controls. Selected text
// keeps the system's highlight, from the accent color in System Settings: a
// gray of the palette would match a row's fill.
func (p palette) theme(base *ui.Theme) *ui.Theme {
	t := *base
	t.Background = p.Paper
	t.Surface = p.Surface
	t.SurfaceHover = p.Surface
	t.SurfacePressed = p.Soft
	t.Border = p.Soft
	t.Text = p.Ink
	t.TextMuted = p.Muted
	t.Accent = p.On
	t.AccentHover = p.On
	t.AccentPressed = p.Muted
	t.AccentText = p.Paper
	t.InactiveAccent = p.On
	t.Danger = p.Ink
	t.Focus = p.Ink
	t.Radius = innerRadius
	t.Spacing = 4
	return &t
}

// applyTheme has the window of the view being made show the palette, light
// or dark as the system is.
func applyTheme() {
	c := ui.Current()
	ui.Effect(func() {
		prefs := c.Preferences()
		c.SetThemes(
			lightPalette.theme(ui.LightTheme().WithPreferences(prefs)),
			darkPalette.theme(ui.DarkTheme().WithPreferences(prefs)))
	})
}

// monoFont draws the timer and the counts: Menlo on macOS, and the system's
// monospaced font where there is no Menlo, as on Windows.
const monoFont = "Menlo, monospace"

// acrylicPaper tints Windows' Acrylic with the paper at 85%, as WinUI does:
// the material alone is grayer than the shell's flyouts.
var acrylicPaper = s.LightDark(lightPalette.Paper.Alpha(0.85), darkPalette.Paper.Alpha(0.85))

// paperColor is the panel's background: the flat paper where no material
// shows, and nothing over macOS's popover material.
func paperColor(vibrant bool) s.Color {
	switch {
	case !vibrant:
		return pal.Paper
	case runtime.GOOS == "windows":
		return acrylicPaper
	}
	return s.Transparent
}

// The motion of the panel: quick changes of color, and rows that glide to
// their new places. The popover itself never animates its size from here:
// AppKit does.
var (
	quick = ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 120 * time.Millisecond}, Colors: true, Opacity: true})
	turn  = ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 180 * time.Millisecond}, Pose: true})
	glide = ui.Animate(&ui.Transition{
		Animation: ui.Animation{Duration: 220 * time.Millisecond}, Position: true, Opacity: true, Pose: true,
		ExitDuration: 120 * time.Millisecond,
	})
)

// The texts.
var (
	titleText   = s.Of(s.FontSize(textTitle), s.TextColor(pal.Ink))
	strongTitle = s.Of(titleText, s.FontWeight(s.Semibold))
	bodyText    = s.Of(s.FontSize(textBody), s.TextColor(pal.Ink))
	note        = s.Of(s.FontSize(textSmall), s.TextColor(pal.Muted))
	monoNote    = s.Of(note, s.Font(monoFont))
	heading     = s.Of(note, s.FontWeight(s.Semibold))
	oneLine     = s.SingleLine(true)

	centered = s.Of(s.Align(s.Center), s.Justify(s.Center))
	square   = s.Of(s.Width(control), s.Height(control), centered)
)

// glyph draws the SF Symbol name, or fallback where there is none; an empty
// name draws fallback everywhere. It follows color.
func glyph(name string, fallback *ui.SVG, size float32, color func() s.Color) {
	if name == "" {
		ui.Icon(fallback).Style(s.Width(size), s.Height(size), s.TextColor(color))
		return
	}
	symbol := symbolOf(name, fallback, size)
	// A symbol does not take the color of the text around it.
	ui.Effect(func() { symbol.Color(color()) })
}

// stillGlyph is a glyph of one color.
func stillGlyph(name string, fallback *ui.SVG, size float32, color s.Color) {
	symbolOf(name, fallback, size).Color(color)
}

func symbolOf(name string, fallback *ui.SVG, size float32) sfsymbols.SymbolElement {
	return sfsymbols.Symbol(name).Size(size).Weight(sfsymbols.Medium).Fallback(fallback)
}

// quiet is the look of a button that shows its fill under the pointer only:
// Muted, and Ink on a wash.
var quiet = s.Of(
	s.Height(control), s.Radius(innerRadius), s.TextColor(pal.Muted), quick,
	s.Hover(s.Background(pal.Selected), s.TextColor(pal.Ink)),
	s.Pressed(s.Background(pal.Selected), s.TextColor(pal.Ink)),
)

// quietButton is a button of the quiet look. content draws what is in it;
// color is that of its glyphs, as the look has it for texts.
func quietButton(label func() string, content func(color func() s.Color)) ui.Element {
	hovered := ui.NewSignal(false)
	color := func() s.Color {
		if hovered.Get() {
			return pal.Ink
		}
		return pal.Muted
	}
	return ui.ButtonBase().Label(label).Tooltip(label).OnHover(hovered.Set).Style(quiet).
		Children(func() { content(color) })
}

// iconButton is a square button of an icon.
func iconButton(name string, icon *ui.SVG, label func() string) ui.Element {
	return quietButton(label, func(color func() s.Color) { glyph(name, icon, 14, color) }).Style(s.Width(control))
}

// textButton is a button of a text, with an icon before it or none.
func textButton(name string, icon *ui.SVG, text, label func() string) ui.Element {
	return quietButton(label, func(color func() s.Color) {
		if icon != nil {
			glyph(name, icon, 14, color)
		}
		ui.Text(text).Style(s.FontSize(textSmall))
	}).Style(s.Padding(0, 6), s.Gap(6))
}

var (
	wideButton = s.Of(s.Height(28), s.Padding(0, 14), s.Radius(radius), s.FontSize(textBody), quick)
	// primary is the one main action of a view: Ink, with the paper's
	// color on it.
	primary = s.Of(wideButton, s.Background(pal.Ink), s.TextColor(pal.Paper), s.FontWeight(s.Semibold),
		s.Pressed(s.Background(pal.Deep)))
	// secondary stands beside primary: a wash, with Ink on it.
	secondary = s.Of(wideButton, s.Background(pal.Hover), s.TextColor(pal.Ink),
		s.Hover(s.Background(pal.Selected)), s.Pressed(s.Background(pal.Selected)))
)

func labelButton(text func() string, look s.Attr) ui.Element {
	return ui.ButtonBase().Style(look).Children(func() { ui.Text(text) })
}

func rule() {
	ui.Box().Style(ruleStyle)
}

var ruleStyle = s.Of(s.Width(s.Fill), s.Height(1), s.NoShrink(true), s.Background(pal.Line))

// quadrantColor marks a task's quadrant: the more important, the darker.
// Every mark stays visible against the row (3:1 or more).
func (p palette) quadrantColor(q int) s.Color {
	switch q {
	case 1:
		return p.Ink
	case 2:
		return p.Deep
	case 3:
		return p.Muted
	case 4:
		return p.Faint
	default:
		return s.Transparent
	}
}

// The fills of a row: a wash under the pointer, and a stronger one for the
// keyboard's selection, so the two read apart.
var (
	rowFill         = s.Of(s.Radius(radius), s.Hover(s.Background(pal.Hover)))
	rowFillSelected = s.Of(s.Background(pal.Selected), s.Hover(s.Background(pal.Selected)))
)
