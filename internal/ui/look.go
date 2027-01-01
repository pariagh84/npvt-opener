package ui

import (
	"image/color"
	"time"

	fyne "fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

func rgb(hex uint32) color.NRGBA {
	return color.NRGBA{R: uint8(hex >> 16), G: uint8(hex >> 8), B: uint8(hex), A: 0xff}
}

var (
	colBack   = rgb(0x0B1210)
	colCard   = rgb(0x161D19)
	colActive = rgb(0x0C3322)
	colLine   = rgb(0x37423B)
	colGreen  = rgb(0x58E08E)
	colDim    = rgb(0x2C5A41)
	colText   = rgb(0xE4EBE6)
	colMuted  = rgb(0x93A098)
	colAmber  = rgb(0xF2C14E)
	colCyan   = rgb(0x78D5E0)
	colRed    = rgb(0xF07167)
)

// look is a dark terminal theme, used whatever the system setting is.
type look struct{ fyne.Theme }

func newLook() fyne.Theme { return look{theme.DefaultTheme()} }

func (l look) Color(n fyne.ThemeColorName, _ fyne.ThemeVariant) color.Color {
	switch n {
	case theme.ColorNameBackground:
		return colBack
	case theme.ColorNameForeground:
		return colText
	case theme.ColorNamePrimary:
		return colGreen
	case theme.ColorNameForegroundOnPrimary:
		return colBack
	case theme.ColorNameSelection, theme.ColorNameHover, theme.ColorNameSeparator:
		return color.Transparent // cards draw their own selection
	case theme.ColorNameOverlayBackground, theme.ColorNameMenuBackground:
		return colCard
	}
	return l.Theme.Color(n, theme.VariantDark)
}

func mono(text string, size float32, c color.Color, bold bool) *canvas.Text {
	t := canvas.NewText(text, c)
	t.TextSize = size
	t.TextStyle = fyne.TextStyle{Monospace: true, Bold: bold}
	return t
}

// --- tappable pieces --------------------------------------------------------

// pressable is a clickable area around any content.
type pressable struct {
	widget.BaseWidget
	content  fyne.CanvasObject
	min      fyne.Size
	onTap    func()
	disabled bool
}

func newPressable(content fyne.CanvasObject, min fyne.Size, tap func()) *pressable {
	p := &pressable{content: content, min: min, onTap: tap}
	p.ExtendBaseWidget(p)
	return p
}

func (p *pressable) CreateRenderer() fyne.WidgetRenderer { return widget.NewSimpleRenderer(p.content) }
func (p *pressable) MinSize() fyne.Size                  { return p.content.MinSize().Max(p.min) }
func (p *pressable) Disabled() bool                      { return p.disabled }
func (p *pressable) Tapped(*fyne.PointEvent) {
	if !p.disabled && p.onTap != nil {
		p.onTap()
	}
}
func (p *pressable) Cursor() desktop.Cursor {
	if p.disabled {
		return desktop.DefaultCursor
	}
	return desktop.PointerCursor
}

func newIcon(res fyne.Resource, tap func()) *pressable {
	img := canvas.NewImageFromResource(theme.NewColoredResource(res, theme.ColorNamePrimary))
	img.FillMode = canvas.ImageFillContain
	img.SetMinSize(fyne.NewSquareSize(22))
	return newPressable(container.NewCenter(img), fyne.NewSquareSize(44), tap)
}

// textLink is a word that acts as a button.
type textLink struct {
	*pressable
	text *canvas.Text
}

func newTextLink(text string, tap func()) *textLink {
	t := canvas.NewText(text, colCyan)
	t.TextSize = 14
	return &textLink{newPressable(container.NewCenter(t), fyne.NewSize(60, 28), tap), t}
}

func (l *textLink) setEnabled(on bool) {
	l.disabled = !on
	l.text.Color = colCyan
	if !on {
		l.text.Color = colLine
	}
	l.text.Refresh()
}

// --- power dial -------------------------------------------------------------

type dialState int

const (
	dialOff dialState = iota
	dialBusy
	dialOn
)

const dialSize = 196

// dial is the round power button. Its ring turns while work is under way.
type dial struct {
	*pressable
	state dialState
	arcs  []*canvas.Arc
	base  []float32 // start angle of each ring arc
	power *canvas.Arc
	stem  *canvas.Line
	rim   *canvas.Circle
	inner *canvas.Circle
	marks []*canvas.Line
	spin  *fyne.Animation
}

func newDial(tap func()) *dial {
	d := &dial{}
	box := container.NewWithoutLayout()
	mid := float32(dialSize) / 2
	ring := func(r float32, width float32) *canvas.Circle {
		c := canvas.NewCircle(color.Transparent)
		c.StrokeWidth = width
		c.Resize(fyne.NewSquareSize(2 * r))
		c.Move(fyne.NewPos(mid-r, mid-r))
		box.Add(c)
		return c
	}
	arc := func(r, from, to, cutout float32) *canvas.Arc {
		a := canvas.NewArc(from, to, cutout, color.Transparent)
		a.Resize(fyne.NewSquareSize(2 * r))
		a.Move(fyne.NewPos(mid-r, mid-r))
		box.Add(a)
		return a
	}
	line := func(x1, y1, x2, y2, width float32) *canvas.Line {
		l := canvas.NewLine(color.Transparent)
		l.StrokeWidth = width
		l.Position1, l.Position2 = fyne.NewPos(mid+x1, mid+y1), fyne.NewPos(mid+x2, mid+y2)
		box.Add(l)
		return l
	}
	d.rim = ring(96, 1)
	for _, span := range [][2]float32{{10, 100}, {130, 220}, {250, 340}} {
		d.arcs = append(d.arcs, arc(80, span[0], span[1], 0.94))
		d.base = append(d.base, span[0])
	}
	d.inner = ring(66, 2)
	const c, e = 78, 20 // corner brackets
	for _, s := range [][2]float32{{-1, -1}, {1, -1}, {-1, 1}, {1, 1}} {
		d.marks = append(d.marks,
			line(s[0]*c, s[1]*c, s[0]*(c-e), s[1]*c, 2),
			line(s[0]*c, s[1]*c, s[0]*c, s[1]*(c-e), 2))
	}
	d.power = arc(21, 35, 325, 0.8)
	d.stem = line(0, -24, 0, -3, 4)

	d.pressable = newPressable(container.New(layout.NewGridWrapLayout(fyne.NewSquareSize(dialSize)), box),
		fyne.NewSquareSize(dialSize), tap)
	d.spin = fyne.NewAnimation(3*time.Second, func(p float32) { d.turn(p * 360) })
	d.spin.RepeatCount = fyne.AnimationRepeatForever
	d.spin.Curve = fyne.AnimationLinear
	d.paint()
	return d
}

func (d *dial) turn(deg float32) {
	for i, a := range d.arcs {
		a.StartAngle, a.EndAngle = d.base[i]+deg, d.base[i]+90+deg
		a.Refresh()
	}
}

func (d *dial) set(s dialState, enabled bool) {
	d.disabled = !enabled
	if s != d.state {
		if s == dialBusy {
			d.spin.Start()
		} else if d.state == dialBusy {
			d.spin.Stop()
			d.turn(0)
		}
		d.state = s
	}
	d.paint()
}

func (d *dial) paint() {
	main, soft := colGreen, colDim
	switch {
	case d.state == dialBusy:
		main = colAmber
	case d.state == dialOff && d.disabled:
		main, soft = colDim, colLine
	}
	d.rim.StrokeColor = soft
	d.inner.StrokeColor = main
	d.inner.FillColor = colBack
	if d.state == dialOn {
		d.inner.FillColor = colActive
	}
	for _, a := range d.arcs {
		a.FillColor = main
		if d.state == dialOff {
			a.FillColor = soft
		}
		a.Refresh()
	}
	for _, m := range d.marks {
		m.StrokeColor = soft
		if d.state == dialOn {
			m.StrokeColor = colText
		}
		m.Refresh()
	}
	d.power.FillColor = main
	d.stem.StrokeColor = main
	d.rim.Refresh()
	d.inner.Refresh()
	d.power.Refresh()
	d.stem.Refresh()
}

// --- cards ------------------------------------------------------------------

func newCard() *canvas.Rectangle {
	r := canvas.NewRectangle(colCard)
	r.StrokeColor = colLine
	r.StrokeWidth = 1
	r.CornerRadius = 4
	return r
}

type serverCard struct {
	widget.BaseWidget
	card        *canvas.Rectangle
	name        *widget.Label
	proto, ping *canvas.Text
}

func newServerCard() *serverCard {
	c := &serverCard{card: newCard(), name: widget.NewLabel(""), proto: mono("", 12, colMuted, false), ping: canvas.NewText("", colAmber)}
	c.name.Truncation = fyne.TextTruncateEllipsis
	c.ping.TextSize = 12
	c.ping.TextStyle.Bold = true
	c.ExtendBaseWidget(c)
	return c
}

func (c *serverCard) CreateRenderer() fyne.WidgetRenderer {
	under := container.New(layout.NewCustomPaddedLayout(0, 10, theme.InnerPadding(), theme.InnerPadding()),
		container.NewHBox(c.proto, layout.NewSpacer(), c.ping))
	body := container.New(layout.NewCustomPaddedVBoxLayout(-4), c.name, under)
	return widget.NewSimpleRenderer(container.New(layout.NewCustomPaddedLayout(2, 2, 0, 0),
		container.NewStack(c.card, container.New(layout.NewCustomPaddedLayout(2, 0, 6, 6), body))))
}
