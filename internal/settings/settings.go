// Package settings is the window that edits gopill's settings file.
package settings

import (
	"fmt"
	"image/color"
	"math"
	"net"
	"os"
	"sync/atomic"

	"gioui.org/app"
	"gioui.org/font"
	"gioui.org/font/gofont"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/AhmedAlaa27/gopill/internal/config"
)

var trackColor = color.NRGBA{R: 0x4a, G: 0x47, B: 0x44, A: 0xff}

// Run shows the settings at path until the window is closed. If they are open already, it brings
// that window to the front instead.
func Run(path string) error {
	w := new(app.Window)
	var raise atomic.Bool
	if !first(fmt.Sprintf("@gopill-settings-%d", os.Getuid()), func() { raise.Store(true); w.Invalidate() }) {
		return nil
	}

	th := material.NewTheme()
	th.Shaper = text.NewShaper(text.WithCollection(gofont.Collection()))
	th.Face = "Noto Sans, Go"
	th.Palette = material.Palette{
		Bg:         color.NRGBA{R: 0x13, G: 0x12, B: 0x11, A: 0xff},
		Fg:         color.NRGBA{R: 0xf4, G: 0xf0, B: 0xea, A: 0xff},
		ContrastBg: color.NRGBA{R: 0x7a, G: 0x66, B: 0xe0, A: 0xff},
		ContrastFg: color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff},
	}

	c, err := config.Load(path)
	f := newForm(c)
	if err != nil {
		f.status = "Couldn't read the current settings. Saving replaces them."
	}

	w.Option(app.Title("gopill settings"), app.Size(400, 579), app.MinSize(400, 579))
	var ops op.Ops
	for {
		switch e := w.Event().(type) {
		case app.DestroyEvent:
			return e.Err
		case app.FrameEvent:
			if raise.Swap(false) {
				w.Perform(system.ActionRaise)
			}
			gtx := app.NewContext(&ops, e)
			paint.Fill(gtx.Ops, th.Bg)
			if f.layout(gtx, th) {
				f.status = "Saved"
				if err := config.Save(path, f.config()); err != nil {
					f.status = "Couldn't save: " + err.Error()
				}
				gtx.Execute(op.InvalidateCmd{})
			}
			e.Frame(gtx.Ops)
		}
	}
}

// first reports whether no other process holds the Unix socket name. If one does, its again is called;
// else this process holds name until it ends.
func first(name string, again func()) bool {
	l, err := net.Listen("unix", name)
	if err == nil {
		go func() {
			for {
				c, err := l.Accept()
				if err != nil {
					return
				}
				c.Close()
				again()
			}
		}()
		return true
	}
	c, err := net.Dial("unix", name)
	if err != nil {
		return true // can't tell: better two windows than none
	}
	c.Close()
	return false
}

// features are the switches, in the order shown.
var features = [...]struct {
	label string
	on    func(*config.Config) *bool
}{
	{"Now playing", func(c *config.Config) *bool { return &c.Media }},
	{"Clock when nothing plays", func(c *config.Config) *bool { return &c.Clock }},
	{"Battery and charger", func(c *config.Config) *bool { return &c.Battery }},
	{"Bluetooth devices", func(c *config.Config) *bool { return &c.Bluetooth }},
	{"Screenshots", func(c *config.Config) *bool { return &c.Screenshots }},
	{"Copied text and images", func(c *config.Config) *bool { return &c.Clipboard }},
	{"“Copy text” button on images", func(c *config.Config) *bool { return &c.CopyText }},
}

// form is the settings being edited.
type form struct {
	cfg    config.Config
	on     [len(features)]widget.Bool
	pos    widget.Enum
	x, y   widget.Float
	save   widget.Clickable
	status string // shown next to the button
}

func newForm(c config.Config) *form {
	f := &form{cfg: c}
	for i := range features {
		f.on[i].Value = *features[i].on(&c)
	}
	f.y.Value = float32(c.OffsetY) / config.MaxY
	f.setPosition(c.Position)
	return f
}

func (f *form) config() config.Config { return f.cfg }

// setPosition also drops an offset that the new position doesn't allow, or that went the other way.
func (f *form) setPosition(p string) {
	turned := config.OnSide(p) != config.OnSide(f.cfg.Position)
	f.cfg.Position, f.pos.Value = p, p
	lo, hi := config.XRange(p)
	if turned || f.cfg.OffsetX < lo || f.cfg.OffsetX > hi {
		f.cfg.OffsetX = 0
	}
	f.x.Value = float32(f.cfg.OffsetX-lo) / float32(hi-lo)
}

func (f *form) slideX(v float32) {
	lo, hi := config.XRange(f.cfg.Position)
	f.cfg.OffsetX = lo + step(v*float32(hi-lo), 10)
	if f.cfg.OffsetX >= -10 && f.cfg.OffsetX <= 10 {
		f.cfg.OffsetX = 0 // one pixel of the slider can be more than a step, and skip it
	}
}

func (f *form) slideY(v float32) { f.cfg.OffsetY = step(v*config.MaxY, 5) }

// step rounds v to a multiple of n.
func step(v float32, n int) int { return n * int(math.Round(float64(v)/float64(n))) }

// update applies input; save reports whether Save was clicked.
func (f *form) update(gtx layout.Context) (save bool) {
	changed := false
	for i := range features {
		if f.on[i].Update(gtx) {
			*features[i].on(&f.cfg) = f.on[i].Value
			changed = true
		}
	}
	if f.pos.Update(gtx) {
		f.setPosition(f.pos.Value)
		changed = true
	}
	if f.x.Update(gtx) {
		f.slideX(f.x.Value)
		changed = true
	}
	if f.y.Update(gtx) {
		f.slideY(f.y.Value)
		changed = true
	}
	if changed {
		f.status = ""
	}
	return f.save.Clicked(gtx)
}

// layout draws the form and reports whether Save was clicked.
func (f *form) layout(gtx layout.Context, th *material.Theme) (save bool) {
	save = f.update(gtx)
	row := func(left, right layout.Widget) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx, layout.Flexed(1, left), layout.Rigid(right))
			})
		})
	}
	heading := func(s string) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := material.Label(th, 16, s)
			l.Font.Weight = font.Bold
			return layout.Inset{Top: 8, Bottom: 6}.Layout(gtx, l.Layout)
		})
	}
	positions := func(name, edge string) layout.FlexChild {
		radio := func(side string) layout.FlexChild {
			if edge == "middle" && side == "center" {
				return layout.Flexed(1, layout.Spacer{}.Layout)
			}
			label := side
			if side == "center" {
				label = "centre"
			}
			return layout.Flexed(1, material.RadioButton(th, &f.pos, edge+"-"+side, label).Layout)
		}
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(0.8, material.Label(th, 14, name).Layout),
				radio("left"), radio("center"), radio("right"))
		})
	}
	slider := func(name string, v *widget.Float, px int) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1.4, material.Label(th, 14, name).Layout),
				layout.Flexed(2, material.Slider(th, v).Layout),
				layout.Flexed(0.8, func(gtx layout.Context) layout.Dimensions {
					l := material.Label(th, 14, fmt.Sprintf("%d px", px))
					l.Alignment = text.End
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return l.Layout(gtx)
				}))
		})
	}

	along := "Sideways"
	if config.OnSide(f.cfg.Position) {
		along = "Up or down"
	}
	rows := []layout.FlexChild{heading("Features")}
	for i := range features {
		sw := material.Switch(th, &f.on[i], features[i].label)
		sw.Color.Disabled, sw.Color.Track = th.Fg, trackColor // its defaults are for a light window
		rows = append(rows, row(material.Label(th, 14, features[i].label).Layout, sw.Layout))
	}
	rows = append(rows, heading("Position"),
		positions("Top", "top"), positions("Middle", "middle"), positions("Bottom", "bottom"),
		slider(along, &f.x, f.cfg.OffsetX), slider("From the edge", &f.y, f.cfg.OffsetY),
		layout.Rigid(layout.Spacer{Height: 12}.Layout),
		row(material.Label(th, 13, f.status).Layout, material.Button(th, &f.save, "Save").Layout))
	layout.UniformInset(unit.Dp(20)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	})
	return save
}
