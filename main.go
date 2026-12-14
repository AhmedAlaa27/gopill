// gopill: a hidden pill at the screen edge for GNOME (XWayland) showing what's playing.
package main

import (
	"context"
	"flag"
	"image"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"gioui.org/app"
	"gioui.org/font/gofont"
	"gioui.org/io/clipboard"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"github.com/AhmedAlaa27/gopill/internal/clip"
	"github.com/AhmedAlaa27/gopill/internal/config"
	"github.com/AhmedAlaa27/gopill/internal/hw"
	"github.com/AhmedAlaa27/gopill/internal/media"
	"github.com/AhmedAlaa27/gopill/internal/ocr"
	"github.com/AhmedAlaa27/gopill/internal/open"
	"github.com/AhmedAlaa27/gopill/internal/pic"
	"github.com/AhmedAlaa27/gopill/internal/settings"
	"github.com/AhmedAlaa27/gopill/internal/shots"
	"github.com/AhmedAlaa27/gopill/internal/ui"
	"github.com/AhmedAlaa27/gopill/internal/xwin"
)

// hoverEvent is the pointer entering (true) or leaving the input region.
type hoverEvent bool

func main() {
	// EGL misdetects the Xlib display as Wayland when WAYLAND_DISPLAY is set and crashes.
	os.Setenv("EGL_PLATFORM", "x11")
	edit := flag.Bool("settings", false, "open the settings window")
	flag.Parse()
	path, err := config.Path()
	if err != nil {
		log.Fatal(err)
	}
	show := run
	if *edit {
		show = settings.Run
	}
	go func() {
		if err := show(path); err != nil {
			log.Fatal(err)
		}
		os.Exit(0)
	}()
	app.Main()
}

// run shows the pill with the settings at path.
func run(path string) error {
	cfg, err := config.Load(path)
	if err != nil {
		log.Println("settings:", err)
	}
	pos := place(cfg)

	x, err := xwin.Open()
	if err != nil {
		return err
	}
	defer x.Close()

	w := new(app.Window)
	w.Option(app.Title("gopill"), app.Size(pos.Window()), app.Decorated(false))

	th := material.NewTheme()
	th.Shaper = text.NewShaper(text.WithCollection(gofont.Collection()))
	th.Face = "Noto Sans, Go"

	var (
		ops      op.Ops
		attached bool
		shaped   image.Rectangle
		m        = ui.NewModel()
		view     ui.View
		ms       media.State          // active player
		art      image.Image          // ms.Track's cover; the previous one until loaded, nil if none
		clipPNG  []byte               // last copied image, written to disk only if opened
		events   = make(chan any, 16) // event sources -> UI loop; only the loop touches state
	)
	m.Place, m.NoClock = pos, !cfg.Clock
	view.CopyText = cfg.CopyText && ocr.Available()
	send := func(ev any) {
		events <- ev
		w.Invalidate()
	}
	go func() {
		for h := range x.Hover() {
			send(hoverEvent(h))
		}
	}()
	if cfg.Media {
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
	}
	if cfg.Battery || cfg.Bluetooth {
		go func() {
			ch := make(chan hw.Event)
			go func() {
				for ev := range ch {
					if wanted(cfg, ev.Kind) {
						send(ev)
					}
				}
			}()
			for {
				log.Println("battery, bluetooth:", hw.Watch(context.Background(), ch))
				time.Sleep(5 * time.Second) // ponytail: fixed retry, as for media
			}
		}()
	}
	if cfg.Screenshots || cfg.Clipboard { // for the clipboard, to know which images are screenshots
		go func() {
			home, _ := os.UserHomeDir()
			ud, _ := os.ReadFile(filepath.Join(home, ".config", "user-dirs.dirs"))
			ch := make(chan string)
			go func() {
				for p := range ch {
					if !cfg.Screenshots {
						send(shotSkipped{})
						continue
					}
					img, err := decodeThumb(p)
					if err != nil {
						log.Println("screenshot:", err) // still peek, without a thumbnail
					}
					send(shotEvent{p, img})
				}
			}()
			dir := shots.Dir(home, ud)
			for {
				// GNOME creates the folder on the first screenshot; make it now so the watch can start.
				if err := os.MkdirAll(dir, 0o755); err != nil {
					log.Println("screenshots:", err)
				}
				log.Println("screenshots:", shots.Watch(context.Background(), dir, ch))
				time.Sleep(5 * time.Second) // ponytail: fixed retry, as for media
			}
		}()
	}
	if cfg.Clipboard {
		go func() {
			ch := make(chan clip.Item)
			go func() {
				for it := range ch {
					if it.PNG == nil {
						// TextTarget stats the path: done here, a hung mount can't freeze the UI loop.
						target, _ := open.TextTarget(it.Text)
						send(clipText{ui.PreviewText(it.Text, 60), target})
						continue
					}
					img, err := pic.Decode(it.PNG)
					if err != nil {
						log.Println("clipboard image:", err)
						continue
					}
					send(clipImage{it.PNG, pic.Thumb(img, 112)})
				}
			}()
			for {
				log.Println("clipboard:", clip.Watch(context.Background(), ch))
				time.Sleep(5 * time.Second) // ponytail: fixed retry, as for media
			}
		}()
	}
	go watchConfig(cfg, path)
	for {
		switch e := w.Event().(type) {
		case app.DestroyEvent:
			return e.Err
		case app.X11ViewEvent:
			if e.Valid() {
				if err := x.Attach(uint32(e.Window), pos.Origin); err != nil {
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
							// The old cover stays until the new one is in: the whole card takes its
							// colour, so clearing it would flash grey on every track change.
							if u == "" {
								art = nil
							} else {
								go func() {
									ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
									defer cancel()
									img, err := media.FetchArt(ctx, u)
									if err != nil {
										log.Println("art:", err)
										img = nil // no cover rather than the previous track's
									}
									send(artLoaded{u, img})
								}()
							}
						}
						ms = ev
						m.SetPlayer(ms.Player != "", e.Now)
					case hw.Event:
						if ev.Kind == hw.PluggedIn || ev.Kind == hw.Recovered {
							m.Release(e.Now) // a waiting "Battery critical" is over
						}
						if ev.Kind != hw.Recovered {
							m.ShowPeek(hwPeek(ev), e.Now)
						}
					case shotEvent:
						m.ShowPeek(ui.Peek{Kind: ui.PeekScreenshot, Title: "Screenshot", Thumb: ev.img, OpenTarget: ev.path}, e.Now)
					case shotSkipped:
						m.SkipScreenshot(e.Now)
					case clipText:
						if ev.preview != "" {
							m.ShowPeek(ui.Peek{Kind: ui.PeekText, Title: "Copied", Detail: ev.preview, OpenTarget: ev.target}, e.Now)
						}
					case clipImage:
						clipPNG = ev.png
						m.ShowPeek(ui.Peek{Kind: ui.PeekImage, Title: "Copied image", Thumb: ev.img}, e.Now)
					case readDone:
						text, msg := ev.result(clip.Copies())
						if text != "" {
							gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(text))})
						}
						if p, ok := readPeek(text, msg, cfg.Clipboard); ok {
							m.ShowPeek(p, e.Now)
						}
						if text == "" && msg == "" && m.Peek().Busy {
							m.Dismiss(e.Now) // dropped for a newer copy that shows no peek itself
						}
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
			if r := m.Input(e.Size, gtx.Dp); attached && r != shaped {
				x.SetInput(r, m.Strip(e.Size))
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
			case ui.ActCopyText:
				p, png, copies := m.Peek(), clipPNG, clip.Copies()
				if !p.HasImage() {
					break // replaced since it was drawn
				}
				m.ShowPeek(ui.Peek{Kind: ui.PeekText, Title: "Reading text…", Busy: true}, e.Now)
				go func() {
					text, err := readImage(p, png)
					if err != nil {
						log.Println("copy text:", err)
					}
					send(readDone{copies, text, err})
				}()
			case ui.ActSettings:
				go openSettings()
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

// place is where cfg puts the pill.
func place(cfg config.Config) ui.Place {
	p := ui.Place{Bottom: strings.HasPrefix(cfg.Position, "bottom-"), Middle: config.OnSide(cfg.Position),
		OffX: cfg.OffsetX, Lift: unit.Dp(cfg.OffsetY)}
	switch {
	case strings.HasSuffix(cfg.Position, "-left"):
		p.Side = -1
	case strings.HasSuffix(cfg.Position, "-right"):
		p.Side = 1
	}
	return p
}

// wanted reports whether cfg asks for hardware events of kind k: both halves share one watcher.
func wanted(cfg config.Config, k hw.Kind) bool {
	if k == hw.Connected || k == hw.Disconnected {
		return cfg.Bluetooth
	}
	return cfg.Battery
}

// watchConfig restarts gopill when the settings at path stop being cur. The process ID stays, so
// systemd doesn't notice.
func watchConfig(cur config.Config, path string) {
	ch := make(chan string)
	go func() {
		for range ch {
			if !changed(cur, path) {
				continue
			}
			exe, err := os.Executable()
			if err == nil {
				err = syscall.Exec(exe, os.Args, os.Environ())
			}
			log.Println("settings: restart:", err)
		}
	}()
	dir, name := filepath.Split(path)
	for {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			log.Println("settings:", err)
		}
		log.Println("settings:", shots.WatchDir(context.Background(), dir, func(n string) bool { return n == name }, ch))
		time.Sleep(5 * time.Second) // ponytail: fixed retry, as for media
	}
}

// changed reports whether the settings at path can be read and differ from cur.
func changed(cur config.Config, path string) bool {
	c, err := config.Load(path)
	if err != nil {
		log.Println("settings:", err)
		return false
	}
	return c != cur
}

// artLoaded is cover art fetched for url; img is nil if that failed.
type artLoaded struct {
	url string
	img image.Image
}

// clipText is copied text's preview and Open target ("" if none).
type clipText struct {
	preview, target string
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

// decodeThumb loads a screenshot as a thumbnail 112 px high (2x the 28 dp peek thumbnail plus headroom).
func decodeThumb(path string) (image.Image, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	img, err := pic.Decode(b)
	if err != nil {
		return nil, err
	}
	return pic.Thumb(img, 112), nil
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

// openSettings starts the settings window. setsid makes it independent: saving there restarts this
// process, which would then never learn that a child of its own had ended.
func openSettings() {
	exe, err := os.Executable()
	if err == nil {
		err = exec.Command("setsid", "--fork", exe, "-settings").Run()
	}
	if err != nil {
		log.Println("settings:", err)
	}
}

// hwPeek is what to show for a battery or Bluetooth change.
func hwPeek(ev hw.Event) ui.Peek {
	p := ui.Peek{Kind: ui.PeekBattery, Title: ui.PreviewText(ev.Name, 60)}
	if ev.Percent >= 0 {
		p.Detail = strconv.Itoa(ev.Percent) + "%"
	}
	switch ev.Kind {
	case hw.PluggedIn:
		p.Kind, p.Title = ui.PeekCharger, "Charging"
		if ev.Percent == 100 {
			p.Title = "Plugged in"
		}
	case hw.Unplugged:
		p.Title = "On battery"
	case hw.Low:
		p.Title = "Battery low"
	case hw.Critical:
		p.Kind, p.Title, p.Hold = ui.PeekCritical, "Battery critical", true
	case hw.Connected, hw.Disconnected:
		p.Kind = ui.PeekBluetooth
		if ev.Audio {
			p.Kind = ui.PeekHeadset
		}
		if ev.Kind == hw.Disconnected {
			p.Detail = "Disconnected"
		} else if p.Detail == "" {
			p.Detail = "Connected"
		}
	}
	return p
}

// shotSkipped is a new screenshot while screenshot pop-ups are off.
type shotSkipped struct{}

// readDone is the text read from an image; copies is clip.Copies() when it was asked for.
type readDone struct {
	copies uint64
	text   string
	err    error
}

// result is what to copy, or what to say instead; neither if something newer was copied meanwhile.
func (r readDone) result(copies uint64) (text, msg string) {
	switch {
	case copies != r.copies:
		return "", ""
	case r.err != nil:
		return "", "Couldn't read text"
	case r.text == "":
		return "", "No text found"
	}
	return r.text, ""
}

// readPeek is what to show once an image was read, if anything. Copied text is the clipboard
// watcher's to announce, if that is on.
func readPeek(text, msg string, clipboard bool) (ui.Peek, bool) {
	switch {
	case msg != "":
		return ui.Peek{Kind: ui.PeekText, Title: msg}, true
	case text != "" && !clipboard:
		return ui.Peek{Kind: ui.PeekText, Title: "Copied", Detail: ui.PreviewText(text, 60)}, true
	}
	return ui.Peek{}, false
}

// readImage reads the text in p's image: a screenshot's file, or the copied png.
func readImage(p ui.Peek, png []byte) (string, error) {
	if p.Kind == ui.PeekScreenshot {
		var err error
		if png, err = os.ReadFile(p.OpenTarget); err != nil {
			return "", err
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return ocr.Text(ctx, png)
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
