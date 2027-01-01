package ui

import (
	"image"
	"image/color"
	"math"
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
	colHover  = rgb(0x1D2721)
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
	case theme.ColorNameDisabled:
		return colMuted // also the second line of a row
	case theme.ColorNamePrimary, theme.ColorNameHyperlink:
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

func pad(top, bottom, left, right float32, o fyne.CanvasObject) *fyne.Container {
	return container.New(layout.NewCustomPaddedLayout(top, bottom, left, right), o)
}

// --- tappable pieces --------------------------------------------------------

// pressable is a clickable area around any content.
type pressable struct {
	widget.BaseWidget
	content fyne.CanvasObject
	shade   *canvas.Rectangle
	min     fyne.Size
	onTap   func()
}

func newPressable(content fyne.CanvasObject, min fyne.Size, radius float32, tap func()) *pressable {
	p := &pressable{content: content, min: min, onTap: tap, shade: canvas.NewRectangle(color.Transparent)}
	p.shade.CornerRadius = radius
	p.ExtendBaseWidget(p)
	return p
}

func (p *pressable) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(container.NewStack(p.content, p.shade))
}
func (p *pressable) MinSize() fyne.Size { return p.content.MinSize().Max(p.min) }
func (p *pressable) Tapped(*fyne.PointEvent) {
	if p.onTap != nil {
		p.onTap()
	}
}
func (p *pressable) Cursor() desktop.Cursor { return desktop.PointerCursor }
func (p *pressable) paint(c color.Color)    { p.shade.FillColor = c; p.shade.Refresh() }
func (p *pressable) MouseIn(*desktop.MouseEvent) {
	p.paint(color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0x18})
}
func (p *pressable) MouseMoved(*desktop.MouseEvent) {}
func (p *pressable) MouseOut()                      { p.paint(color.Transparent) }

func newIcon(res fyne.Resource, tap func()) *pressable {
	img := canvas.NewImageFromResource(theme.NewThemedResource(res))
	img.FillMode = canvas.ImageFillContain
	img.SetMinSize(fyne.NewSquareSize(20))
	return newPressable(container.NewCenter(img), fyne.NewSquareSize(36), 18, tap)
}

// pill is a rounded text button.
type pill struct {
	*pressable
	text *canvas.Text
}

func newPill(text string, size fyne.Size, fill, ink color.Color, tap func()) *pill {
	bg := canvas.NewRectangle(fill)
	bg.CornerRadius = size.Height / 2
	t := canvas.NewText(text, ink)
	t.TextSize = 13
	t.TextStyle.Bold = true
	return &pill{newPressable(container.NewStack(bg, pad(0, 0, 14, 14, container.NewCenter(t))), size, size.Height/2, tap), t}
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
	ready bool
	arcs  []*canvas.Arc
	base  []float32 // start angle of each ring arc
	power *canvas.Arc
	stem  *canvas.Line
	rim   *canvas.Circle
	inner *canvas.Circle
	marks []*canvas.Line
	spin  *fyne.Animation
	done  *canvas.Arc // how much of the work is finished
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
	d.done = arc(91, 0, 0, 0.95)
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
		fyne.NewSquareSize(dialSize), dialSize/2, tap)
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

// set changes the state. ready dims the button while there is nothing to connect to.
func (d *dial) set(s dialState, ready bool) {
	d.ready = ready
	if s != d.state {
		if s == dialBusy {
			d.spin.Start()
		} else if d.state == dialBusy {
			d.spin.Stop()
			d.turn(0)
		}
		d.state = s
	}
	d.progress(0)
	d.paint()
}

// progress shows a fraction from 0 to 1 on the rim.
func (d *dial) progress(p float32) {
	d.done.Hidden = p <= 0
	d.done.StartAngle, d.done.EndAngle = 0, 360*min(1, p)
	d.done.FillColor = colAmber
	d.done.Refresh()
}

func (d *dial) paint() {
	main, soft := colGreen, colDim
	switch {
	case d.state == dialBusy:
		main = colAmber
	case d.state == dialOff && !d.ready:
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

// --- top panel --------------------------------------------------------------

const heroHeight = 330

// heroLayout stretches the backdrop, centres the controls and puts the tools in
// the top right corner.
type heroLayout struct{}

func (heroLayout) MinSize([]fyne.CanvasObject) fyne.Size { return fyne.NewSize(400, heroHeight) }
func (heroLayout) Layout(o []fyne.CanvasObject, s fyne.Size) {
	o[0].Resize(s)
	o[1].Resize(s)
	tools := o[2].MinSize()
	o[2].Resize(tools)
	o[2].Move(fyne.NewPos(s.Width-tools.Width-8, 8))
}

const dialTop = 14

// newBackdrop draws a field of dots that lights up in rings around the dial,
// brighter while *on is true.
func newBackdrop(on *bool) *canvas.Raster {
	var last image.Image
	var lastOn bool
	return canvas.NewRaster(func(w, h int) image.Image {
		if last != nil && last.Bounds() == image.Rect(0, 0, w, h) && lastOn == *on {
			return last
		}
		lastOn = *on
		last = drawBackdrop(w, h, *on)
		return last
	})
}

func drawBackdrop(w, h int, on bool) image.Image {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	scale := float64(h) / heroHeight
	glow, dots := 0.55, 0.5
	if on {
		glow, dots = 1, 1
	}
	const step = 11.0
	cx, cy := float64(w)/2/scale, float64(dialTop+dialSize/2)
	mix := func(a, b uint8, t float64) uint8 { return uint8(float64(a) + (float64(b)-float64(a))*t) }
	halo := rgb(0x14573A)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			px, py := float64(x)/scale, float64(y)/scale
			d := math.Hypot(px-cx, py-cy)
			fade := min(1, (heroHeight-py)/90) // meet the list without an edge
			g := glow * 0.75 * fade * math.Exp(-d*d/(2*105*105))
			c := color.NRGBA{mix(colBack.R, halo.R, g), mix(colBack.G, halo.G, g), mix(colBack.B, halo.B, g), 255}

			// The nearest dot, measured from the centre so the field is symmetric.
			gx, gy := cx+math.Round((px-cx)/step)*step, cy+math.Round((py-cy)/step)*step
			r := math.Hypot(gx-cx, gy-cy)
			wave := math.Pow(max(0, math.Cos((r-112)/46*2*math.Pi)), 2)
			t := dots * fade * (0.1 + 0.75*wave*math.Exp(-max(0, r-112)/95))
			t *= max(0, min(1, 1.6-math.Hypot(px-gx, py-gy))) // soft round dot
			if r < 100 || gy > dialTop+dialSize && math.Abs(gx-cx) < 150 {
				t = 0 // keep the dial and the text below it clear
			}
			img.SetNRGBA(x, y, color.NRGBA{mix(c.R, colGreen.R, t), mix(c.G, colGreen.G, t), mix(c.B, colGreen.B, t), 255})
		}
	}
	return img
}

// --- server card ------------------------------------------------------------

type signalLayout struct{}

func (signalLayout) MinSize([]fyne.CanvasObject) fyne.Size { return fyne.NewSize(19, 16) }
func (signalLayout) Layout(o []fyne.CanvasObject, s fyne.Size) {
	for i, b := range o {
		h := float32(4 + 4*i)
		b.Resize(fyne.NewSize(4, h))
		b.Move(fyne.NewPos(float32(i)*5, (s.Height+16)/2-h))
	}
}

// serverCard is one server in the list. Its look is a pure function of these
// fields, applied on every refresh.
type serverCard struct {
	widget.BaseWidget
	card      *canvas.Rectangle
	flag      *canvas.Text
	name, sub *widget.Label
	signal    *fyne.Container
	ping      *canvas.Text
	connect   *pill
	level     int
	ink       color.Color
	selected  bool
	connected bool
	hovered   bool
}

func newServerCard() *serverCard {
	c := &serverCard{card: canvas.NewRectangle(colCard), flag: canvas.NewText("", colText),
		name: widget.NewLabel(""), sub: widget.NewLabel(""), signal: container.New(signalLayout{}),
		ping: canvas.NewText("", colMuted), ink: colMuted}
	c.card.CornerRadius = 10
	c.flag.TextSize = 25
	c.name.TextStyle.Bold = true
	c.name.Truncation = fyne.TextTruncateEllipsis
	c.sub.Truncation = fyne.TextTruncateEllipsis
	c.sub.SizeName = theme.SizeNameCaptionText
	c.sub.Importance = widget.LowImportance
	for range 4 {
		bar := canvas.NewRectangle(colLine)
		bar.CornerRadius = 1.5
		c.signal.Add(bar)
	}
	c.ping.TextSize = 13
	c.ping.TextStyle.Bold = true
	c.connect = newPill("Connect", fyne.NewSize(84, 30), colGreen, colBack, nil)
	c.ExtendBaseWidget(c)
	return c
}

func (c *serverCard) CreateRenderer() fyne.WidgetRenderer {
	words := container.New(layout.NewCustomPaddedVBoxLayout(-13), c.name, c.sub)
	width := canvas.NewRectangle(color.Transparent)
	width.SetMinSize(fyne.NewSize(44, 1))
	right := container.NewHBox(container.NewCenter(c.signal), container.NewCenter(c.ping), pad(0, 0, 4, 0, container.NewCenter(c.connect)))
	body := container.NewBorder(nil, nil, container.NewStack(width, container.NewCenter(c.flag)), pad(0, 0, 0, 10, right), words)
	c.tint()
	return &cardRenderer{widget.NewSimpleRenderer(pad(3, 3, 12, 12, container.NewStack(c.card, pad(2, 2, 4, 0, body)))), c}
}

type cardRenderer struct {
	fyne.WidgetRenderer
	card *serverCard
}

func (r *cardRenderer) Refresh() { r.card.tint(); r.WidgetRenderer.Refresh() }

func (c *serverCard) tint() {
	c.card.FillColor, c.card.StrokeColor, c.card.StrokeWidth = colCard, colLine, 1
	if c.hovered {
		c.card.FillColor = colHover
	}
	if c.connected {
		c.card.FillColor = colActive
	}
	if c.connected || c.selected {
		c.card.StrokeColor, c.card.StrokeWidth = colGreen, 2
	}
	c.ping.Color = c.ink
	for i, o := range c.signal.Objects {
		bar := o.(*canvas.Rectangle)
		bar.FillColor = colLine
		if i < c.level {
			bar.FillColor = c.ink
		}
	}
	c.signal.Hidden = c.level == 0
	c.connect.Hidden = !c.selected || c.connected
}

func (c *serverCard) MouseIn(*desktop.MouseEvent)    { c.hovered = true; c.Refresh() }
func (c *serverCard) MouseMoved(*desktop.MouseEvent) {}
func (c *serverCard) MouseOut()                      { c.hovered = false; c.Refresh() }
