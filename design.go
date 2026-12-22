package main

import (
	"runtime"

	"github.com/egoist/mygo/plugins/sfsymbols"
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
	Ink, Paper, Surface, Soft ui.Color
	Deep, Muted, Faint        ui.Color
	Hover, Selected, Line     ui.Color
	// On fills a switch that is on, under its white knob: Ink in the
	// light, a gray in the dark, where an Ink track would hide the knob.
	On ui.Color
}

// The paper is the background of WinUI's flyouts (the fallback of their
// Acrylic): the panel matches the system's own flyouts on Windows, and
// a macOS window in the break prompt.
var lightPalette = palette{
	Ink: ui.Hex("#0E0E10"), Paper: ui.Hex("#F9F9F9"), Surface: ui.Hex("#F0F0F1"), Soft: ui.Hex("#E4E4E6"),
	Deep: ui.Hex("#333337"), Muted: ui.Hex("#56565B"), Faint: ui.Hex("#737378"),
	Hover: ui.Hex("#0E0E10").Alpha(0.045), Selected: ui.Hex("#0E0E10").Alpha(0.08), Line: ui.Hex("#0E0E10").Alpha(0.09),
	On: ui.Hex("#0E0E10"),
}

var darkPalette = palette{
	Ink: ui.Hex("#F4F4F5"), Paper: ui.Hex("#2C2C2E"), Surface: ui.Hex("#3A3A3C"), Soft: ui.Hex("#464648"),
	Deep: ui.Hex("#DCDCE0"), Muted: ui.Hex("#C4C4C9"), Faint: ui.Hex("#9E9EA3"),
	Hover: ui.Hex("#F4F4F5").Alpha(0.06), Selected: ui.Hex("#F4F4F5").Alpha(0.10), Line: ui.Hex("#F4F4F5").Alpha(0.10),
	On: ui.Hex("#8E8E93"),
}

func applyPalette(c *ui.Context) palette {
	p := lightPalette
	if c.Theme().Dark {
		p = darkPalette
	}
	t := *c.Theme()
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
	// Selected text keeps the system's highlight, from the accent color
	// in System Settings: a gray of the palette would match a row's fill.
	t.Radius = innerRadius
	t.Spacing = 4
	c.SetTheme(&t)
	return p
}

// monoFont draws the timer and the counts: Menlo on macOS, and the system's
// monospaced font where there is no Menlo, as on Windows.
const monoFont = "Menlo, monospace"

// paperColor is the panel's background. Where no material shows, it is
// the flat paper. Over macOS's popover material it is nothing. Over
// Windows' Acrylic it is the paper at 85%, as WinUI tints its Acrylic:
// the material alone is grayer than the shell's flyouts.
func paperColor(c *ui.Context, p palette) ui.Color {
	if !c.Vibrancy() {
		return p.Paper
	}
	if runtime.GOOS == "windows" {
		return p.Paper.Alpha(0.85)
	}
	return ui.Transparent
}

// glyph draws the SF Symbol name, or fallback where there is none; an empty
// name draws fallback everywhere.
func glyph(c *ui.Context, name string, fallback *ui.SVG, size float32, color ui.Color) ui.Element {
	if name == "" {
		return ui.Icon(c, fallback).Size(size, size).TextColor(color)
	}
	return sfsymbols.Symbol(c, name).Size(size).Color(color).Weight(sfsymbols.Medium).Fallback(fallback).Element
}

// iconButton is a square button of an icon: Muted, and Ink on a wash
// under the pointer.
func iconButton(c *ui.Context, name string, icon *ui.SVG, label string, p palette) ui.Element {
	b := ui.ButtonBase(c).Label(label).Tooltip(label).Size(control, control).Radius(innerRadius)
	color := p.Muted
	if b.Hovered() || b.Pressed() {
		color = p.Ink
		b.Background(p.Selected)
	}
	b.Children(func() { glyph(c, name, icon, 14, color) })
	return b
}

// textButton is a button of a text, with an icon before it or none.
func textButton(c *ui.Context, name string, icon *ui.SVG, text, label string, p palette) ui.Element {
	b := ui.ButtonBase(c).Label(label).Tooltip(label).Height(control).Padding(0, 6).Radius(innerRadius)
	color := p.Muted
	if b.Hovered() || b.Pressed() {
		color = p.Ink
		b.Background(p.Selected)
	}
	b.Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			if icon != nil {
				glyph(c, name, icon, 14, color)
			}
			ui.Text(c, text).FontSize(textSmall).TextColor(color)
		})
	})
	return b
}

// primaryButton is the one main action of a view: Ink, with the paper's
// color on it.
func primaryButton(c *ui.Context, text string, p palette) ui.Element {
	b := ui.ButtonBase(c).Label(text).Height(28).Padding(0, 14).Radius(radius).Background(p.Ink)
	if b.Pressed() {
		b.Background(p.Deep)
	}
	b.Children(func() {
		ui.Text(c, text).FontSize(textBody).FontWeight(600).TextColor(p.Paper)
	})
	return b
}

// secondaryButton stands beside primaryButton: a wash, with Ink on it.
func secondaryButton(c *ui.Context, text string, p palette) ui.Element {
	b := ui.ButtonBase(c).Label(text).Height(28).Padding(0, 14).Radius(radius).Background(p.Hover)
	if b.Hovered() || b.Pressed() {
		b.Background(p.Selected)
	}
	b.Children(func() {
		ui.Text(c, text).FontSize(textBody).TextColor(p.Ink)
	})
	return b
}

func rule(c *ui.Context, p palette) {
	ui.Box(c).FillWidth().Height(1).Background(p.Line)
}

// sectionHeading names a group of rows or settings.
func sectionHeading(c *ui.Context, p palette, title string) ui.Element {
	return ui.Text(c, title).FontSize(textSmall).FontWeight(600).TextColor(p.Muted)
}

// quadrantColor marks a task's quadrant: the more important, the darker.
// Every mark stays visible against the row (3:1 or more).
func quadrantColor(q int, p palette) ui.Color {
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
		return ui.Transparent
	}
}

// taskCard fills a task row: a wash under the pointer, and a stronger one
// for the keyboard's selection, so the two read apart.
func taskCard(e ui.Element, p palette, hovered, selected bool) ui.Element {
	fill := ui.Transparent
	if hovered {
		fill = p.Hover
	}
	if selected {
		fill = p.Selected
	}
	return e.Background(fill).Radius(radius)
}
