// gopill: a hidden top-centre pill for GNOME (XWayland) showing what's playing.
package main

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"log"
	"os"
	"path/filepath"
	"time"

	"gioui.org/app"
	"gioui.org/font/gofont"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget/material"
	"golang.org/x/image/draw"

	"github.com/AhmedAlaa27/gopill/internal/clip"
	"github.com/AhmedAlaa27/gopill/internal/media"
	"github.com/AhmedAlaa27/gopill/internal/open"
	"github.com/AhmedAlaa27/gopill/internal/shots"
	"github.com/AhmedAlaa27/gopill/internal/ui"
	"github.com/AhmedAlaa27/gopill/internal/xwin"
)

const cardW, cardH = 360, 160 // window size = expanded card (dp)

// hoverEvent is the pointer entering (true) or leaving the input region.
type hoverEvent bool

func main() {
	// EGL misdetects the Xlib display as Wayland when WAYLAND_DISPLAY is set and crashes.
	os.Setenv("EGL_PLATFORM", "x11")
	go func() {
		if err := run(); err != nil {
			log.Fatal(err)
		}
		os.Exit(0)
	}()
	app.Main()
}

func run() error {
	x, err := xwin.Open()
	if err != nil {
		return err
	}
	defer x.Close()

	w := new(app.Window)
	w.Option(app.Title("gopill"), app.Size(unit.Dp(cardW), unit.Dp(cardH)), app.Decorated(false))

	th := material.NewTheme()
	th.Shaper = text.NewShaper(text.WithCollection(gofont.Collection()))

	var (
		ops      op.Ops
		attached bool
		shaped   image.Rectangle
		m        = ui.NewModel()
		view     ui.View
		ms       media.State          // active player
		art      image.Image          // ms.Track's cover, nil until loaded
		clipPNG  []byte               // last copied image, written to disk only if opened
		events   = make(chan any, 16) // event sources -> UI loop; only the loop touches state
	)
	send := func(ev any) {
		events <- ev
		w.Invalidate()
	}
	go func() {
		for h := range x.Hover() {
			send(hoverEvent(h))
		}
	}()
	go func() {
		ch := make(chan media.State)
		go func() {
			for st := range ch {
				send(st)
			}
		}()
		for {
			log.Println("media:", media.Watch(context.Background(), ch))
			time.Sleep(5 * time.Second) // ponytail: fixed retry; session bus restarts are rare
		}
	}()
	go func() {
		home, _ := os.UserHomeDir()
		ud, _ := os.ReadFile(filepath.Join(home, ".config", "user-dirs.dirs"))
		ch := make(chan string)
		go func() {
			for p := range ch {
				img, err := decodeThumb(p)
				if err != nil {
					log.Println("screenshot:", err) // still peek, without a thumbnail
				}
				send(shotEvent{p, img})
			}
		}()
		log.Println("screenshots:", shots.Watch(context.Background(), shots.Dir(home, ud), ch))
	}()
	go func() {
		ch := make(chan clip.Item)
		go func() {
			for it := range ch {
				if it.PNG == nil {
					send(it)
					continue
				}
				img, err := png.Decode(bytes.NewReader(it.PNG))
				if err != nil {
					log.Println("clipboard image:", err)
					continue
				}
				send(clipImage{it.PNG, thumb(img, 112)})
			}
		}()
		for {
			log.Println("clipboard:", clip.Watch(context.Background(), ch))
			time.Sleep(5 * time.Second) // ponytail: fixed retry, as for media
		}
	}()
	for {
		switch e := w.Event().(type) {
		case app.DestroyEvent:
			return e.Err
		case app.X11ViewEvent:
			if e.Valid() {
				if err := x.Attach(uint32(e.Window)); err != nil {
					return err
				}
				attached = true
				shaped = image.Rectangle{}
			}
		case app.FrameEvent:
			gtx := app.NewContext(&ops, e)
		drain:
			for {
				select {
				case ev := <-events:
					switch ev := ev.(type) {
					case hoverEvent:
						m.Hover(bool(ev), e.Now)
					case media.State:
						if id := ev.Track.ID; id != "" && id != ms.Track.ID {
							m.ShowPeek(ui.Peek{Kind: ui.PeekTrack, Title: ev.Track.Title, Detail: ev.Track.Artist}, e.Now)
						}
						if u := ev.Track.ArtURL; u != ms.Track.ArtURL {
							art = nil
							if u != "" {
								go func() {
									img, err := media.FetchArt(context.Background(), u)
									if err != nil {
										log.Println("art:", err)
										return
									}
									send(artLoaded{u, img})
								}()
							}
						}
						ms = ev
					case shotEvent:
						m.ShowPeek(ui.Peek{Kind: ui.PeekScreenshot, Title: "Screenshot", Detail: filepath.Base(ev.path), Thumb: ev.img, OpenTarget: ev.path}, e.Now)
					case clip.Item:
						if p := ui.PreviewText(ev.Text, 60); p != "" {
							target, _ := open.TextTarget(ev.Text)
							m.ShowPeek(ui.Peek{Kind: ui.PeekText, Title: "Copied", Detail: p, OpenTarget: target}, e.Now)
						}
					case clipImage:
						clipPNG = ev.png
						m.ShowPeek(ui.Peek{Kind: ui.PeekImage, Title: "Copied image", Thumb: ev.img}, e.Now)
					case artLoaded:
						if ev.url == ms.Track.ArtURL {
							art = ev.img
						}
					}
				default:
					break drain
				}
			}
			if m.Tick(e.Now) {
				gtx.Execute(op.InvalidateCmd{})
			} else if exp := m.Expiry(); !exp.IsZero() {
				gtx.Execute(op.InvalidateCmd{At: exp})
			}
			if r := m.Rect(e.Size, gtx.Dp); attached && r != shaped {
				x.SetInput(r)
				shaped = r
			}
			switch view.Layout(gtx, th, m, ms, art, e.Now) {
			case ui.ActPrev:
				control(ms.Player, "Previous")
			case ui.ActPlayPause:
				control(ms.Player, "PlayPause")
			case ui.ActNext:
				control(ms.Player, "Next")
			case ui.ActOpen:
				openPeek(m.Peek(), clipPNG)
				m.Dismiss(e.Now)
			case ui.ActSeek:
				player, id, pos := ms.Player, ms.Track.ID, view.SeekTo
				go func() {
					if err := media.SetPosition(player, id, pos); err != nil {
						log.Println("media:", err)
					}
				}()
			}
			e.Frame(gtx.Ops)
		}
	}
}

// artLoaded is cover art fetched for url.
type artLoaded struct {
	url string
	img image.Image
}

// clipImage is a copied PNG and its thumbnail.
type clipImage struct {
	png []byte
	img image.Image
}

// shotEvent is a new screenshot file and its thumbnail (nil if it didn't decode).
type shotEvent struct {
	path string
	img  image.Image
}

func decodeThumb(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		return nil, err
	}
	return thumb(img, 112), nil
}

// thumb scales img to h px high (2x the 40 dp peek thumbnail plus headroom), keeping its aspect.
func thumb(img image.Image, h int) image.Image {
	b := img.Bounds()
	if b.Dy() <= h {
		return img
	}
	dst := image.NewRGBA(image.Rect(0, 0, max(1, b.Dx()*h/b.Dy()), h))
	draw.ApproxBiLinear.Scale(dst, dst.Bounds(), img, b, draw.Src, nil)
	return dst
}

// openPeek opens p's target; a copied image is saved to the cache first.
func openPeek(p ui.Peek, png []byte) {
	go func() {
		target := p.OpenTarget
		if target == "" && p.Kind == ui.PeekImage {
			cache, err := os.UserCacheDir()
			if err != nil {
				log.Println("open:", err)
				return
			}
			if target, err = open.SaveClipPNG(filepath.Join(cache, "gopill"), png); err != nil {
				log.Println("open:", err)
				return
			}
		}
		if err := open.Launch(target); err != nil {
			log.Println("open:", err)
		}
	}()
}

func control(player, method string) {
	if player == "" {
		return
	}
	go func() {
		if err := media.Control(player, method); err != nil {
			log.Println("media:", err)
		}
	}()
}
