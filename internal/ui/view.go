package ui

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/gesture"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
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
	ActCopyText
	ActSeek     // to View.SeekTo
	ActSettings // right click
)

const (
	radius     = unit.Dp(30)
	coverH     = unit.Dp(176)
	pad        = unit.Dp(16) // text and bar inset from the card's sides
	waveLength = unit.Dp(22)
	waveHeight = unit.Dp(3) // amplitude
	wavePeriod = 1500 * time.Millisecond
	waveEase   = 200 * time.Millisecond // wave flattening on pause, rising on play

	shadowN, shadowA = 8, 6       // shadow layers and the alpha of each
	bgA              = 0xc2       // with the shadow underneath, backgrounds are 80 % opaque
	glowL, glowA     = 0.05, 0x70 // brightness cap and alpha of each of a peek's two glows
	openL            = 0.12       // brightness cap of a peek's buttons
	scrimA           = 0xb8       // each of the two fades on the cover behind title and artist
)

var (
	nearBlack = color.NRGBA{R: 0x13, G: 0x12, B: 0x11, A: 0xff}
	fgColor   = color.NRGBA{R: 0xf4, G: 0xf0, B: 0xea, A: 0xff}
	dimColor  = alpha(fgColor, 0xc0)

	icPrev  = mustIcon(icons.AVSkipPrevious)
	icPlay  = mustIcon(icons.AVPlayArrow)
	icPause = mustIcon(icons.AVPause)
	icNext  = mustIcon(icons.AVSkipNext)
	icCopy  = mustIcon(icons.ContentContentCopy)
	icImage = mustIcon(icons.ImageImage)
	icShot  = mustIcon(icons.ImagePhotoCamera)

	icCharger   = mustIcon(icons.ImageFlashOn)
	icBattery   = mustIcon(icons.DeviceBatteryStd)
	icCritical  = mustIcon(icons.DeviceBatteryAlert)
	icBluetooth = mustIcon(icons.DeviceBluetooth)
	icHeadset   = mustIcon(icons.HardwareHeadset)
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
	prev, play, next, open, copyText widget.Clickable
	menu                             bool // only its address is used: the target of right clicks

	CopyText bool // offer Copy text on peeks with an image
	bar      gesture.Click
	SeekTo   time.Duration           // set with ActSeek
	imgs     map[image.Image]picture // so a frame doesn't re-upload or re-average
	amp      float32                 // wave amplitude, 0..1
	ampAt    time.Time               // when amp was last updated
}

// picture is an uploaded image and its average colour.
type picture struct {
	op  paint.ImageOp
	avg color.NRGBA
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
	case v.copyText.Clicked(gtx):
		act = ActCopyText
	}
	for {
		e, ok := gtx.Event(pointer.Filter{Target: &v.menu, Kinds: pointer.Press})
		if !ok {
			break
		}
		if e, ok := e.(pointer.Event); ok && e.Buttons.Contain(pointer.ButtonSecondary) {
			act = ActSettings
		}
	}

	a := m.Opacity()
	if a == 0 {
		return act
	}
	win := gtx.Constraints.Max
	r := m.Rect(win, gtx.Dp)
	defer paint.PushOpacity(gtx.Ops, a).Pop()
	rad := min(gtx.Dp(radius), r.Dy()/2, r.Dx()/2)
	shadow(gtx, r, rad)
	defer clip.UniformRRect(r, rad).Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, &v.menu)

	// Content is laid out at its final place and size and revealed by the growing clip: no reflow.
	// Its background reaches past that size, for the spring's overshoot.
	to := m.target(m.Shown(), win, gtx.Dp)
	top := nearBlack
	if m.Shown() == Card && ms.Player != "" {
		top = tint(v.colour(art))
	}
	gradient(gtx, f32.Pt(0, float32(to.Min.Y)), alpha(top, bgA), f32.Pt(0, float32(to.Max.Y)), alpha(nearBlack, bgA))
	defer op.Offset(to.Min).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(to.Size())
	switch m.Shown() {
	case Card:
		if ms.Player != "" || !m.NoClock { // else it is closing because the player quit
			v.card(gtx, th, ms, art, now, &act)
		}
	case Peeking:
		v.peek(gtx, th, m.Peek(), ms, art, now)
	}
	return act
}

func (v *View) card(gtx layout.Context, th *material.Theme, ms media.State, art image.Image, now time.Time, act *Action) {
	if ms.Player == "" {
		tm, date := timeAndDate(now)
		layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(label(th, tm, 14, fgColor, font.Bold)),
				layout.Rigid(label(th, " · "+date, 14, dimColor, font.Normal)),
			)
		})
		gtx.Execute(op.InvalidateCmd{At: now.Truncate(time.Minute).Add(time.Minute)})
		return
	}
	col := v.colour(art)
	inner := cardW - 2*pad
	place(gtx, 12, 12, cardW-24, coverH, func(gtx layout.Context) layout.Dimensions {
		v.image(art, cardW-24, coverH, 22)(gtx)
		sz := gtx.Constraints.Max
		// 1 px larger than the cover, or its anti-aliased edge would shine through
		defer clip.UniformRRect(image.Rectangle{Max: sz}.Inset(-1), gtx.Dp(22)+1).Push(gtx.Ops).Pop()
		// two fades on top of each other: a soft start, and scrimA where the text begins
		for _, from := range []unit.Dp{16, 60} {
			gradient(gtx, f32.Pt(0, float32(gtx.Dp(from))), alpha(tint(col), 0), f32.Pt(0, float32(gtx.Dp(112))), alpha(tint(col), scrimA))
		}
		return layout.Inset{Left: pad, Right: pad, Bottom: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical, Spacing: layout.SpaceStart}.Layout(gtx,
				layout.Rigid(label(th, ms.Track.Title, 20, fgColor, font.Bold)),
				layout.Rigid(label(th, ms.Track.Artist, 14, dimColor, font.Normal)),
			)
		})
	})

	if name := playerName(ms.Player); name != "" {
		_, n := utf8.DecodeRuneInString(name)
		place(gtx, pad, 200, 20, 20, func(gtx layout.Context) layout.Dimensions {
			paint.FillShape(gtx.Ops, accent(col), clip.Ellipse{Max: gtx.Constraints.Max}.Op(gtx.Ops))
			return layout.Center.Layout(gtx, label(th, name[:n], 12, nearBlack, font.Bold))
		})
		place(gtx, pad+28, 200, inner-28, 20, func(gtx layout.Context) layout.Dimensions {
			return layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.Y = 0 // W keeps it, which would stretch the label
				return label(th, name, 13, dimColor, font.Normal)(gtx)
			})
		})
	}

	if ms.Track.Length > 0 { // ads, streams: no length, no bar
		pos := ms.Position(now)
		place(gtx, pad, 228, inner, 16, func(gtx layout.Context) layout.Dimensions {
			return v.progress(gtx, ms, pos, accent(col), now, act)
		})
		place(gtx, pad, 246, inner, 18, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Spacing: layout.SpaceBetween}.Layout(gtx,
				layout.Rigid(label(th, clock(pos), 12, dimColor, font.Normal)),
				layout.Rigid(label(th, clock(ms.Track.Length), 12, dimColor, font.Normal)),
			)
		})
	}

	playIc := icPlay
	if ms.Status == media.Playing {
		playIc = icPause
	}
	const size, gap = unit.Dp(50), unit.Dp(16)
	x := (cardW - 3*size - 2*gap) / 2
	place(gtx, x, 276, size, size, button(&v.prev, icPrev, "Previous"))
	place(gtx, x+size+gap, 276, size, size, button(&v.play, playIc, "Play/Pause"))
	place(gtx, x+2*(size+gap), 276, size, size, button(&v.next, icNext, "Next"))
}

// progress draws the bar, wavy up to pos, filling gtx; a click on it seeks.
func (v *View) progress(gtx layout.Context, ms media.State, pos time.Duration, c color.NRGBA, now time.Time, act *Action) layout.Dimensions {
	sz := gtx.Constraints.Max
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

	v.amp, v.ampAt = ease(v.amp, now.Sub(v.ampAt), ms.Status == media.Playing), now
	if ms.Status == media.Playing || v.amp > 0 {
		gtx.Execute(op.InvalidateCmd{}) // the wave moves
	}

	x, mid := float32(float64(sz.X)*float64(pos)/float64(ms.Track.Length)), float32(sz.Y)/2
	line := func(from, to float32, c color.NRGBA, y func(x float32) float32) {
		var p clip.Path
		p.Begin(gtx.Ops)
		p.MoveTo(f32.Pt(from, y(from)))
		for i := from + 2; i < to; i += 2 {
			p.LineTo(f32.Pt(i, y(i)))
		}
		p.LineTo(f32.Pt(to, y(to)))
		paint.FillShape(gtx.Ops, c, clip.Stroke{Path: p.End(), Width: float32(gtx.Dp(3))}.Op())
	}
	shift := float64(now.UnixMilli()%wavePeriod.Milliseconds()) / float64(wavePeriod.Milliseconds())
	if x < float32(sz.X) {
		line(x, float32(sz.X), alpha(fgColor, 0x2c), func(float32) float32 { return mid })
	}
	if x > 0 {
		line(0, x, c, func(x float32) float32 {
			return mid + v.amp*float32(gtx.Dp(waveHeight))*float32(math.Sin(2*math.Pi*(float64(x)/float64(gtx.Dp(waveLength))-shift)))
		})
	}
	k := gtx.Dp(6)
	c0 := image.Pt(min(max(int(x), k), sz.X-k), sz.Y/2)
	paint.FillShape(gtx.Ops, fgColor, clip.Ellipse{Min: c0.Sub(image.Pt(k, k)), Max: c0.Add(image.Pt(k, k))}.Op(gtx.Ops))
	return layout.Dimensions{Size: sz}
}

func (v *View) peek(gtx layout.Context, th *material.Theme, p Peek, ms media.State, art image.Image, now time.Time) {
	var col color.NRGBA
	var ic *widget.Icon // drawn when there is no picture
	pic := p.Thumb
	switch p.Kind {
	case PeekTrack:
		pic, col = art, v.colour(art)
	case PeekText:
		ic, col = icCopy, color.NRGBA{R: 0x7c, G: 0x6b, B: 0xf0, A: 0xff}
	case PeekImage:
		ic, col = icImage, color.NRGBA{R: 0x3b, G: 0x8b, B: 0xff, A: 0xff}
	case PeekScreenshot:
		ic, col = icShot, color.NRGBA{R: 0x35, G: 0xc7, B: 0x59, A: 0xff}
	case PeekCharger:
		ic, col = icCharger, color.NRGBA{R: 0x35, G: 0xc7, B: 0x59, A: 0xff}
	case PeekBattery:
		ic, col = icBattery, color.NRGBA{R: 0xf5, G: 0xa5, B: 0x24, A: 0xff}
	case PeekCritical:
		ic, col = icCritical, color.NRGBA{R: 0xff, G: 0x45, B: 0x3a, A: 0xff}
	case PeekBluetooth:
		ic, col = icBluetooth, color.NRGBA{R: 0x3b, G: 0x8b, B: 0xff, A: 0xff}
	case PeekHeadset:
		ic, col = icHeadset, color.NRGBA{R: 0x3b, G: 0x8b, B: 0xff, A: 0xff}
	}
	for _, to := range []float32{0.35, 0.6} { // two, for a softer end
		glow := darken(col, glowL)
		gradient(gtx, f32.Point{}, alpha(glow, glowA), f32.Pt(to*float32(gtx.Constraints.Max.X), 0), alpha(glow, 0))
	}

	btn := func(gtx layout.Context, c *widget.Clickable, text string) layout.Dimensions {
		b := material.Button(th, c, text)
		b.Background, b.Color = darken(col, openL), fgColor
		b.TextSize, b.CornerRadius = 12, 14
		b.Inset = layout.Inset{Top: 5, Bottom: 5, Left: 12, Right: 12}
		return layout.Inset{Left: 8}.Layout(gtx, b.Layout)
	}
	row := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if pic != nil || ic == nil {
					return v.image(pic, 28, 28, 14)(gtx)
				}
				gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(28), gtx.Dp(28)))
				paint.FillShape(gtx.Ops, col, clip.Ellipse{Max: gtx.Constraints.Max}.Op(gtx.Ops))
				return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Dp(18)
					return ic.Layout(gtx, fgColor)
				})
			}),
			layout.Rigid(layout.Spacer{Width: 10}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if p.Kind != PeekTrack {
					return layout.Dimensions{}
				}
				return layout.Inset{Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return bars(gtx, accent(col), ms.Status == media.Playing, now)
				})
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				w, detail := gtx.Constraints.Max.X, p.Detail
				if p.Title != "" && detail != "" {
					detail = " · " + detail
				}
				return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Max.X = titleMax(w, p.Detail)
						return label(th, p.Title, 14, fgColor, font.Bold)(gtx)
					}),
					layout.Flexed(1, label(th, detail, 14, dimColor, font.Normal)),
				)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !v.CopyText || !p.HasImage() {
					return layout.Dimensions{}
				}
				return btn(gtx, &v.copyText, "Copy text")
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if p.OpenTarget == "" && p.Kind != PeekImage {
					return layout.Dimensions{}
				}
				return btn(gtx, &v.open, "Open")
			}),
		)
	}
	layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 6, Right: 6}.Layout(gtx, row)
	})
}

// titleMax is how wide a peek's title may get in a row w wide, leaving room for detail.
func titleMax(w int, detail string) int {
	if detail == "" {
		return w
	}
	return w * 65 / 100
}

// bars draws three small level bars, moving while playing.
func bars(gtx layout.Context, c color.NRGBA, playing bool, now time.Time) layout.Dimensions {
	const n = 3
	w, gap, low, high := gtx.Dp(3), gtx.Dp(2), gtx.Dp(5), gtx.Dp(14)
	for i := range n {
		h := low
		if playing {
			// each bar has its own whole number of cycles in 3 s, so the loop has no jump
			t := float64(now.UnixMilli()%3000) / 3000
			h += int(float64(high-low) * (0.5 + 0.5*math.Sin(2*math.Pi*(float64([n]int{4, 5, 3}[i])*t+0.2*float64(i)))))
		}
		x := i * (w + gap)
		paint.FillShape(gtx.Ops, c, clip.UniformRRect(image.Rect(x, (high-h)/2, x+w, (high+h)/2), w/2).Op(gtx.Ops))
	}
	if playing {
		gtx.Execute(op.InvalidateCmd{})
	}
	return layout.Dimensions{Size: image.Pt(n*w+(n-1)*gap, high)}
}

// image draws img at w×h dp, cropped to fill, with corners of radius rad; a placeholder if nil.
func (v *View) image(img image.Image, w, h, rad unit.Dp) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		sz := image.Pt(gtx.Dp(w), gtx.Dp(h))
		defer clip.UniformRRect(image.Rectangle{Max: sz}, gtx.Dp(rad)).Push(gtx.Ops).Pop()
		if img == nil {
			paint.Fill(gtx.Ops, alpha(fgColor, 0x0c))
			return layout.Dimensions{Size: sz}
		}
		gtx.Constraints = layout.Exact(sz)
		return widget.Image{Src: v.picture(img).op, Fit: widget.Cover, Position: layout.Center}.Layout(gtx)
	}
}

func (v *View) picture(img image.Image) picture {
	p, ok := v.imgs[img]
	if !ok {
		if len(v.imgs) >= 4 || v.imgs == nil {
			v.imgs = map[image.Image]picture{} // ponytail: drop all; only art + one thumb are live
		}
		p = picture{paint.NewImageOp(img), average(img)}
		v.imgs[img] = p
	}
	return p
}

// colour is img's average colour; nearBlack if nil.
func (v *View) colour(img image.Image) color.NRGBA {
	if img == nil {
		return nearBlack
	}
	return v.picture(img).avg
}

// place lays out w in exactly wd×h dp at (x, y) dp.
func place(gtx layout.Context, x, y, wd, h unit.Dp, w layout.Widget) {
	defer op.Offset(image.Pt(gtx.Dp(x), gtx.Dp(y))).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(wd), gtx.Dp(h)))
	w(gtx)
}

// gradient fills the current clip with c1 up to p1, fading to c2 at p2 and beyond.
func gradient(gtx layout.Context, p1 f32.Point, c1 color.NRGBA, p2 f32.Point, c2 color.NRGBA) {
	paint.LinearGradientOp{Stop1: p1, Color1: c1, Stop2: p2, Color2: c2}.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
}

// shadow draws a soft shadow around and under a rounded rect. Gio has no blur: stacked layers.
func shadow(gtx layout.Context, r image.Rectangle, rad int) {
	for i := range shadowN {
		d := gtx.Dp(unit.Dp(2 * (i + 1)))
		s := r.Inset(-d).Add(image.Pt(0, gtx.Dp(4)))
		paint.FillShape(gtx.Ops, color.NRGBA{A: shadowA}, clip.UniformRRect(s, rad+d).Op(gtx.Ops))
	}
}

func label(th *material.Theme, s string, size unit.Sp, c color.NRGBA, w font.Weight) layout.Widget {
	l := material.Label(th, size, s)
	l.Color, l.Font.Weight, l.MaxLines = c, w, 1
	return l.Layout
}

// button draws a round icon button filling gtx.
func button(c *widget.Clickable, ic *widget.Icon, desc string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return c.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			semantic.Button.Add(gtx.Ops)
			semantic.DescriptionOp(desc).Add(gtx.Ops)
			sz := gtx.Constraints.Max
			if c.Pressed() {
				mid := layout.FPt(sz).Mul(0.5)
				defer op.Affine(f32.AffineId().Scale(mid, f32.Pt(0.92, 0.92))).Push(gtx.Ops).Pop()
			}
			bg := alpha(fgColor, 0x12)
			if c.Hovered() {
				bg.A = 0x24
			}
			paint.FillShape(gtx.Ops, bg, clip.Ellipse{Max: sz}.Op(gtx.Ops))
			layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Dp(28)
				return ic.Layout(gtx, fgColor)
			})
			return layout.Dimensions{Size: sz}
		})
	}
}

// ease moves the wave amplitude towards 1 (up) or 0 for a frame dt after the last one.
func ease(amp float32, dt time.Duration, up bool) float32 {
	dt = min(dt, 20*time.Millisecond) // nothing is drawn while paused: the first frame comes late
	step := float32(dt) / float32(waveEase)
	if up {
		return min(1, amp+step)
	}
	return max(0, amp-step)
}

// seekAt maps x on a bar w px wide to a position in a track of length l.
func seekAt(x, w int, l time.Duration) time.Duration {
	if w <= 0 {
		return 0
	}
	return time.Duration(float64(l) * float64(min(max(x, 0), w)) / float64(w))
}

// timeAndDate is what the card shows without a player, e.g. "2:32 PM" and "Monday, 14 December".
func timeAndDate(now time.Time) (tm, date string) {
	return now.Format("3:04 PM"), now.Format("Monday, 2 January")
}

func clock(d time.Duration) string {
	s := int(d.Seconds())
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

// playerName is a readable name for an MPRIS bus name: "org.mpris.MediaPlayer2.spotify" -> "Spotify".
func playerName(bus string) string {
	name, _, _ := strings.Cut(strings.TrimPrefix(bus, "org.mpris.MediaPlayer2."), ".")
	r, n := utf8.DecodeRuneInString(name)
	if n == 0 {
		return ""
	}
	return string(unicode.ToUpper(r)) + name[n:]
}

func alpha(c color.NRGBA, a uint8) color.NRGBA {
	c.A = a
	return c
}

// average is img's average colour, vivid pixels counting more; nearBlack if it has none.
func average(img image.Image) color.NRGBA {
	if img == nil {
		return nearBlack
	}
	var r, g, b, sum float64
	bd := img.Bounds()
	dx, dy := max(1, bd.Dx()/32), max(1, bd.Dy()/32)
	for y := bd.Min.Y; y < bd.Max.Y; y += dy {
		for x := bd.Min.X; x < bd.Max.X; x += dx {
			c := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
			w := float64(c.A) * (32 + float64(max(c.R, c.G, c.B)-min(c.R, c.G, c.B)))
			r, g, b, sum = r+w*float64(c.R), g+w*float64(c.G), b+w*float64(c.B), sum+w
		}
	}
	if sum == 0 {
		return nearBlack
	}
	ch := func(v float64) uint8 { return uint8(math.Round(v / sum)) }
	return color.NRGBA{R: ch(r), G: ch(g), B: ch(b), A: 0xff}
}

// darken scales c down to a luminance of at most lum.
func darken(c color.NRGBA, lum float64) color.NRGBA {
	r, g, b := linear(c)
	k := min(1, lum/luminance(r, g, b)) // black: +Inf, so 1
	return fromLinear(r*k, g*k, b*k)
}

// tint is c darkened enough to be a background for fgColor and dimColor, but not below nearBlack.
func tint(c color.NRGBA) color.NRGBA {
	c = darken(c, 0.02)
	if luminance(linear(c)) < luminance(linear(nearBlack)) {
		return nearBlack
	}
	return c
}

// accent is c lightened enough to stand out on tint(c).
func accent(c color.NRGBA) color.NRGBA {
	r, g, b := linear(c)
	l := luminance(r, g, b)
	k := max(0, (0.4-l)/(1-l)) // share of white
	if k == 0 {
		return c
	}
	return fromLinear(r+(1-r)*k, g+(1-g)*k, b+(1-b)*k)
}

// linear is c's channels in linear light, 0..1, ignoring alpha.
func linear(c color.NRGBA) (r, g, b float64) {
	return toLinear(float64(c.R) / 255), toLinear(float64(c.G) / 255), toLinear(float64(c.B) / 255)
}

func fromLinear(r, g, b float64) color.NRGBA {
	ch := func(v float64) uint8 { return uint8(math.Round(255 * toSRGB(v))) }
	return color.NRGBA{R: ch(r), G: ch(g), B: ch(b), A: 0xff}
}

// luminance is the WCAG relative luminance of a colour in linear light.
func luminance(r, g, b float64) float64 { return 0.2126*r + 0.7152*g + 0.0722*b }

func toLinear(v float64) float64 {
	if v <= 0.04045 {
		return v / 12.92
	}
	return math.Pow((v+0.055)/1.055, 2.4)
}

func toSRGB(v float64) float64 {
	if v <= 0.0031308 {
		return v * 12.92
	}
	return 1.055*math.Pow(v, 1/2.4) - 0.055
}
