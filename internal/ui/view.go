package ui

import (
	"fmt"
	"image"
	"image/color"
	"time"

	"gioui.org/font"
	"gioui.org/gesture"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"golang.org/x/exp/shiny/materialdesign/icons"

	"github.com/AhmedAlaa27/gopill/internal/media"
)

// Action is what a click asked for.
type Action int

const (
	ActNone Action = iota
	ActPrev
	ActPlayPause
	ActNext
	ActOpen
	ActSeek // to View.SeekTo
)

const radius = unit.Dp(18)

var (
	bgColor  = color.NRGBA{R: 0x20, G: 0x1e, B: 0x1c, A: 0xff}
	fgColor  = color.NRGBA{R: 0xf4, G: 0xf0, B: 0xea, A: 0xff}
	dimColor = color.NRGBA{R: 0xf4, G: 0xf0, B: 0xea, A: 0xa0}

	icPrev  = mustIcon(icons.AVSkipPrevious)
	icPlay  = mustIcon(icons.AVPlayArrow)
	icPause = mustIcon(icons.AVPause)
	icNext  = mustIcon(icons.AVSkipNext)
)

func mustIcon(data []byte) *widget.Icon {
	ic, err := widget.NewIcon(data)
	if err != nil {
		panic(err)
	}
	return ic
}

// View draws the model and turns clicks into Actions.
type View struct {
	prev, play, next, open widget.Clickable
	bar                    gesture.Click
	SeekTo                 time.Duration                 // set with ActSeek
	imgs                   map[image.Image]paint.ImageOp // uploaded images, so a frame doesn't re-upload
}

// Layout draws the current phase into the whole window and returns the clicked Action.
func (v *View) Layout(gtx layout.Context, th *material.Theme, m *Model, ms media.State, art image.Image, now time.Time) Action {
	act := ActNone
	switch {
	case v.prev.Clicked(gtx):
		act = ActPrev
	case v.play.Clicked(gtx):
		act = ActPlayPause
	case v.next.Clicked(gtx):
		act = ActNext
	case v.open.Clicked(gtx):
		act = ActOpen
	}

	win := gtx.Constraints.Max
	r := m.Rect(win, gtx.Dp)
	// fade in over the first 14 dp of height, so the 2 px hidden strip is invisible
	a := min(1, max(0, float32(r.Dy()-stripH)/float32(gtx.Dp(14))))
	if a == 0 {
		return act
	}
	defer paint.PushOpacity(gtx.Ops, a).Pop()
	defer clip.UniformRRect(r, min(gtx.Dp(radius), r.Dy()/2, r.Dx()/2)).Push(gtx.Ops).Pop()
	paint.Fill(gtx.Ops, bgColor)

	// Content is laid out at its final size and revealed by the growing clip: no reflow.
	switch m.Phase() {
	case Card:
		gtx.Constraints = layout.Exact(win)
		v.card(gtx, th, ms, art, now, &act)
	case Peeking:
		w := gtx.Dp(peekW)
		defer op.Offset(image.Pt((win.X-w)/2, 0)).Push(gtx.Ops).Pop()
		gtx.Constraints = layout.Exact(image.Pt(w, gtx.Dp(peekH)))
		v.peek(gtx, th, m.Peek(), art)
	}
	return act
}

func (v *View) card(gtx layout.Context, th *material.Theme, ms media.State, art image.Image, now time.Time, act *Action) {
	if ms.Player == "" {
		layout.Center.Layout(gtx, label(th, "Nothing playing", 16, fgColor, font.Normal))
		return
	}
	pos := ms.Position(now)
	if ms.Status == media.Playing && ms.Track.Length > 0 {
		gtx.Execute(op.InvalidateCmd{At: now.Truncate(time.Second).Add(time.Second)}) // tick the progress bar
	}
	playIc := icPlay
	if ms.Status == media.Playing {
		playIc = icPause
	}
	layout.UniformInset(16).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(v.image(art, 96, 96)),
					layout.Rigid(layout.Spacer{Width: 14}.Layout),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(label(th, ms.Track.Title, 16, fgColor, font.Bold)),
							layout.Rigid(label(th, ms.Track.Artist, 13, dimColor, font.Normal)),
							layout.Rigid(layout.Spacer{Height: 8}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return layout.Flex{}.Layout(gtx,
									layout.Rigid(button(th, &v.prev, icPrev, "Previous")),
									layout.Rigid(button(th, &v.play, playIc, "Play/Pause")),
									layout.Rigid(button(th, &v.next, icNext, "Next")),
								)
							}),
						)
					}),
				)
			}),
			layout.Rigid(layout.Spacer{Height: 10}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if ms.Track.Length == 0 {
					return layout.Dimensions{} // ads, streams: no length, no bar
				}
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						// 16 dp tall hit area, 4 dp bar centred in it
						sz := image.Pt(gtx.Constraints.Max.X, gtx.Dp(16))
						for {
							e, ok := v.bar.Update(gtx.Source)
							if !ok {
								break
							}
							if e.Kind == gesture.KindPress {
								v.SeekTo, *act = seekAt(e.Position.X, sz.X, ms.Track.Length), ActSeek
							}
						}
						area := clip.Rect{Max: sz}.Push(gtx.Ops)
						v.bar.Add(gtx.Ops)
						pointer.CursorPointer.Add(gtx.Ops)
						area.Pop()
						h := gtx.Dp(4)
						defer op.Offset(image.Pt(0, (sz.Y-h)/2)).Push(gtx.Ops).Pop()
						rr := func(w int) clip.Op {
							return clip.UniformRRect(image.Rectangle{Max: image.Pt(w, h)}, h/2).Op(gtx.Ops)
						}
						paint.FillShape(gtx.Ops, color.NRGBA{R: 0xf4, G: 0xf0, B: 0xea, A: 0x40}, rr(sz.X))
						paint.FillShape(gtx.Ops, fgColor, rr(int(float64(sz.X)*float64(pos)/float64(ms.Track.Length))))
						return layout.Dimensions{Size: sz}
					}),
					layout.Rigid(layout.Spacer{Width: 10}.Layout),
					layout.Rigid(label(th, clock(pos)+" / "+clock(ms.Track.Length), 12, dimColor, font.Normal)),
				)
			}),
		)
	})
}

func (v *View) peek(gtx layout.Context, th *material.Theme, p Peek, art image.Image) {
	thumb := p.Thumb
	if p.Kind == PeekTrack {
		thumb = art
	}
	layout.Inset{Left: 10, Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if thumb == nil && p.Kind != PeekTrack {
					return layout.Dimensions{}
				}
				w := unit.Dp(40)
				if thumb != nil {
					b := thumb.Bounds()
					w = min(72, unit.Dp(40*float32(b.Dx())/float32(max(1, b.Dy()))))
				}
				return layout.Inset{Right: 10}.Layout(gtx, v.image(thumb, w, 40))
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(label(th, p.Title, 14, fgColor, font.Bold)),
					layout.Rigid(label(th, p.Detail, 12, dimColor, font.Normal)),
				)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if p.OpenTarget == "" && p.Kind != PeekImage {
					return layout.Dimensions{}
				}
				b := material.Button(th, &v.open, "Open")
				b.Background, b.Color = color.NRGBA{R: 0xf4, G: 0xf0, B: 0xea, A: 0x30}, fgColor
				b.TextSize, b.CornerRadius = 13, 14
				b.Inset = layout.Inset{Top: 6, Bottom: 6, Left: 12, Right: 12}
				return layout.Inset{Left: 8}.Layout(gtx, b.Layout)
			}),
		)
	})
}

// image draws img at w×h dp, cropped to fill, with rounded corners; a placeholder if nil.
func (v *View) image(img image.Image, w, h unit.Dp) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		sz := image.Pt(gtx.Dp(w), gtx.Dp(h))
		defer clip.UniformRRect(image.Rectangle{Max: sz}, gtx.Dp(8)).Push(gtx.Ops).Pop()
		if img == nil {
			paint.Fill(gtx.Ops, color.NRGBA{R: 0xf4, G: 0xf0, B: 0xea, A: 0x18})
			return layout.Dimensions{Size: sz}
		}
		src, ok := v.imgs[img]
		if !ok {
			if len(v.imgs) >= 4 || v.imgs == nil {
				v.imgs = map[image.Image]paint.ImageOp{} // ponytail: drop all; only art + one thumb are live
			}
			src = paint.NewImageOp(img)
			v.imgs[img] = src
		}
		gtx.Constraints = layout.Exact(sz)
		return widget.Image{Src: src, Fit: widget.Cover}.Layout(gtx)
	}
}

func label(th *material.Theme, s string, size unit.Sp, c color.NRGBA, w font.Weight) layout.Widget {
	l := material.Label(th, size, s)
	l.Color, l.Font.Weight, l.MaxLines = c, w, 1
	return l.Layout
}

func button(th *material.Theme, c *widget.Clickable, ic *widget.Icon, desc string) layout.Widget {
	b := material.IconButton(th, c, ic, desc)
	b.Background, b.Color = color.NRGBA{}, fgColor
	b.Size, b.Inset = 24, layout.UniformInset(6)
	return b.Layout
}

// seekAt maps x on a bar w px wide to a position in a track of length l.
func seekAt(x, w int, l time.Duration) time.Duration {
	if w <= 0 {
		return 0
	}
	return time.Duration(float64(l) * float64(min(max(x, 0), w)) / float64(w))
}

func clock(d time.Duration) string {
	s := int(d.Seconds())
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}
