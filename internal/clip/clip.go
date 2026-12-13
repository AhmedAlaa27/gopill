// Package clip reports CLIPBOARD copies (text or PNG) over XFixes, without keeping history.
package clip

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync/atomic"
	"time"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xfixes"
	"github.com/jezek/xgb/xproto"
)

// Item is one copy: Text or PNG is set.
type Item struct {
	Text string
	PNG  []byte
}

const (
	secretHint = "x-kde-passwordManagerHint"
	maxText    = 1 << 20
	maxImage   = 32 << 20
)

var timeout = 2 * time.Second // owner that never answers (a var for tests)

var copies atomic.Uint64

// Copies counts the CLIPBOARD changes seen so far, including ones Watch doesn't report (secrets).
func Copies() uint64 { return copies.Load() }

// priority: image first, then text, best encoding first.
var targets = []string{"image/png", "UTF8_STRING", "text/plain;charset=utf-8", "STRING"}

// pickTarget chooses what to read; secret copies (password managers) are never read.
func pickTarget(offered []string) (target string, secret bool) {
	if slices.Contains(offered, secretHint) {
		return "", true
	}
	for _, t := range targets {
		if slices.Contains(offered, t) {
			return t, false
		}
	}
	return "", false
}

type watcher struct {
	x      *xgb.Conn
	win    xproto.Window
	events chan xgb.Event
	atoms  map[string]xproto.Atom
	names  map[xproto.Atom]string
	next   *xfixes.SelectionNotifyEvent // owner change seen while busy reading
}

// Watch sends an Item for every copy to CLIPBOARD until ctx ends.
func Watch(ctx context.Context, out chan<- Item) error {
	x, err := xgb.NewConn()
	if err != nil {
		return err
	}
	defer x.Close()
	if err := xfixes.Init(x); err != nil {
		return err
	}
	if _, err := xfixes.QueryVersion(x, 5, 0).Reply(); err != nil {
		return err
	}
	w := &watcher{x: x, events: make(chan xgb.Event, 64), atoms: map[string]xproto.Atom{}, names: map[xproto.Atom]string{}}
	for _, n := range append([]string{"CLIPBOARD", "TARGETS", "INCR", "GOPILL_SEL", secretHint}, targets...) {
		r, err := xproto.InternAtom(x, false, uint16(len(n)), n).Reply()
		if err != nil {
			return err
		}
		w.atoms[n], w.names[r.Atom] = r.Atom, n
	}
	// XFixes reports owner changes to this window; reads use their own windows.
	if w.win, err = w.window(); err != nil {
		return err
	}
	if err := xfixes.SelectSelectionInputChecked(x, w.win, w.atoms["CLIPBOARD"], xfixes.SelectionEventMaskSetSelectionOwner).Check(); err != nil {
		return err
	}
	go func() {
		defer close(w.events)
		for {
			ev, err := x.WaitForEvent()
			if ev == nil && err == nil {
				return // connection closed
			}
			if ev != nil {
				// Counted here, not after the read: Watch may still be busy with an older copy.
				if _, ok := ev.(xfixes.SelectionNotifyEvent); ok {
					copies.Add(1)
				}
				w.events <- ev
			}
		}
	}()
	stop := context.AfterFunc(ctx, x.Close)
	defer stop()

	for {
		var e xfixes.SelectionNotifyEvent
		if w.next != nil {
			e, w.next = *w.next, nil
		} else {
			ev, ok := <-w.events
			if !ok {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				return errors.New("clip: X connection closed")
			}
			if e, ok = ev.(xfixes.SelectionNotifyEvent); !ok {
				continue
			}
		}
		if e.Owner == 0 || e.Owner == w.win {
			continue
		}
		it, ok := w.read(e.SelectionTimestamp)
		if !ok || w.next != nil {
			continue // a newer copy arrived mid-read: what we got may be its data (a secret too)
		}
		select {
		case out <- it:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// read fetches the copy made at ts; false for secrets, unknown formats, oversize or errors.
// Each read gets a fresh requestor window: destroying it aborts an owner's unfinished INCR
// transfer and makes late replies to it miss, so they can't leak into the next copy.
func (w *watcher) read(ts xproto.Timestamp) (Item, bool) {
	req, err := w.window()
	if err != nil {
		return Item{}, false
	}
	defer xproto.DestroyWindow(w.x, req)
	data, err := w.convert(req, w.atoms["TARGETS"], ts, 4096)
	if err != nil {
		return Item{}, false
	}
	var offered []string
	for i := 0; i+4 <= len(data); i += 4 {
		if n, ok := w.names[xproto.Atom(xgb.Get32(data[i:]))]; ok {
			offered = append(offered, n)
		}
	}
	target, _ := pickTarget(offered) // a secret yields "" too: never read
	switch target {
	case "":
		return Item{}, false
	case "image/png":
		data, err = w.convert(req, w.atoms[target], ts, maxImage)
		return Item{PNG: data}, err == nil && len(data) > 0
	default:
		// ponytail: STRING (Latin-1) is taken as UTF-8; every app here also offers UTF8_STRING
		data, err = w.convert(req, w.atoms[target], ts, maxText)
		return Item{Text: string(data)}, err == nil
	}
}

// window creates an unmapped InputOnly window that receives selection data.
func (w *watcher) window() (xproto.Window, error) {
	win, err := xproto.NewWindowId(w.x)
	if err != nil {
		return 0, err
	}
	scr := xproto.Setup(w.x).DefaultScreen(w.x)
	return win, xproto.CreateWindowChecked(w.x, 0, win, scr.Root, 0, 0, 1, 1, 0, xproto.WindowClassInputOnly,
		scr.RootVisual, xproto.CwEventMask, []uint32{xproto.EventMaskPropertyChange}).Check()
}

// convert asks the owner for target into req and reads the reply, following INCR transfers.
func (w *watcher) convert(req xproto.Window, target xproto.Atom, ts xproto.Timestamp, limit int) ([]byte, error) {
	prop := w.atoms["GOPILL_SEL"]
	xproto.ConvertSelection(w.x, req, w.atoms["CLIPBOARD"], target, prop, ts)
	ev, err := w.wait(func(ev xgb.Event) bool {
		e, ok := ev.(xproto.SelectionNotifyEvent)
		return ok && e.Requestor == req && e.Target == target
	})
	if err != nil {
		return nil, err
	}
	if ev.(xproto.SelectionNotifyEvent).Property == xproto.AtomNone {
		return nil, errors.New("clip: owner refused conversion")
	}
	get := func() (*xproto.GetPropertyReply, error) {
		return xproto.GetProperty(w.x, true, req, prop, xproto.GetPropertyTypeAny, 0, uint32(limit/4+1)).Reply()
	}
	r, err := get() // deleting it also tells an INCR owner to start sending
	if err != nil {
		return nil, err
	}
	if r.Type != w.atoms["INCR"] {
		if r.BytesAfter > 0 || len(r.Value) > limit {
			return nil, fmt.Errorf("clip: over %d bytes", limit)
		}
		return r.Value, nil
	}
	var buf []byte
	for {
		if _, err := w.wait(func(ev xgb.Event) bool {
			e, ok := ev.(xproto.PropertyNotifyEvent)
			return ok && e.Window == req && e.Atom == prop && e.State == xproto.PropertyNewValue
		}); err != nil {
			return nil, err
		}
		r, err := get()
		if err != nil {
			return nil, err
		}
		if len(r.Value) == 0 {
			return buf, nil // zero-length chunk ends the transfer
		}
		if buf = append(buf, r.Value...); len(buf) > limit {
			return nil, fmt.Errorf("clip: over %d bytes", limit)
		}
	}
}

// wait returns the first event matching ok, remembering the latest owner change seen meanwhile.
func (w *watcher) wait(ok func(xgb.Event) bool) (xgb.Event, error) {
	t := time.NewTimer(timeout)
	defer t.Stop()
	for {
		select {
		case ev, open := <-w.events:
			if !open {
				return nil, errors.New("clip: X connection closed")
			}
			if ok(ev) {
				return ev, nil
			}
			if e, isOwner := ev.(xfixes.SelectionNotifyEvent); isOwner {
				w.next = &e
			}
		case <-t.C:
			return nil, errors.New("clip: owner timed out")
		}
	}
}
