// Package clip reports CLIPBOARD copies (text or PNG) over XFixes, without keeping history.
package clip

import (
	"context"
	"errors"
	"fmt"
	"slices"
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
	timeout    = 2 * time.Second // owner that never answers
)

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
	// An unmapped InputOnly window to receive the selection into.
	if w.win, err = xproto.NewWindowId(x); err != nil {
		return err
	}
	scr := xproto.Setup(x).DefaultScreen(x)
	if err := xproto.CreateWindowChecked(x, 0, w.win, scr.Root, 0, 0, 1, 1, 0, xproto.WindowClassInputOnly,
		scr.RootVisual, xproto.CwEventMask, []uint32{xproto.EventMaskPropertyChange}).Check(); err != nil {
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
		if !ok {
			continue
		}
		select {
		case out <- it:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// read fetches the copy made at ts; false for secrets, unknown formats, oversize or errors.
func (w *watcher) read(ts xproto.Timestamp) (Item, bool) {
	data, err := w.convert(w.atoms["TARGETS"], ts, 4096)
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
		data, err = w.convert(w.atoms[target], ts, maxImage)
		return Item{PNG: data}, err == nil && len(data) > 0
	default:
		// ponytail: STRING (Latin-1) is taken as UTF-8; every app here also offers UTF8_STRING
		data, err = w.convert(w.atoms[target], ts, maxText)
		return Item{Text: string(data)}, err == nil
	}
}

// convert asks the owner for target and reads the reply, following INCR transfers.
func (w *watcher) convert(target xproto.Atom, ts xproto.Timestamp, limit int) ([]byte, error) {
	prop := w.atoms["GOPILL_SEL"]
	xproto.DeleteProperty(w.x, w.win, prop)
	xproto.ConvertSelection(w.x, w.win, w.atoms["CLIPBOARD"], target, prop, ts)
	ev, err := w.wait(func(ev xgb.Event) bool {
		e, ok := ev.(xproto.SelectionNotifyEvent)
		return ok && e.Requestor == w.win
	})
	if err != nil {
		return nil, err
	}
	if ev.(xproto.SelectionNotifyEvent).Property == xproto.AtomNone {
		return nil, errors.New("clip: owner refused conversion")
	}
	get := func() (*xproto.GetPropertyReply, error) {
		return xproto.GetProperty(w.x, true, w.win, prop, xproto.GetPropertyTypeAny, 0, uint32(limit/4+1)).Reply()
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
			return ok && e.Window == w.win && e.Atom == prop && e.State == xproto.PropertyNewValue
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
