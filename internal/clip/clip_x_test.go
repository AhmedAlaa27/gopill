package clip

import (
	"bufio"
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"
)

// startX runs a private Xvfb for the test, so the user's clipboard is never touched.
func startX(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("Xvfb"); err != nil {
		t.Skip("Xvfb not installed")
	}
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("Xvfb", "-displayfd", "3", "-nolisten", "tcp")
	cmd.ExtraFiles = []*os.File{w}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	w.Close()
	t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
	n, err := bufio.NewReader(r).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("DISPLAY", ":"+strings.TrimSpace(n))
	t.Setenv("XAUTHORITY", "/dev/null")
}

// owner is a fake clipboard owner on its own connection.
type owner struct {
	t    *testing.T
	x    *xgb.Conn
	win  xproto.Window
	reqs chan xproto.SelectionRequestEvent
}

func newOwner(t *testing.T) *owner {
	t.Helper()
	x, err := xgb.NewConn()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(x.Close)
	o := &owner{t: t, x: x, reqs: make(chan xproto.SelectionRequestEvent, 8)}
	scr := xproto.Setup(x).DefaultScreen(x)
	o.win, _ = xproto.NewWindowId(x)
	if err := xproto.CreateWindowChecked(x, 0, o.win, scr.Root, 0, 0, 1, 1, 0, xproto.WindowClassInputOnly, scr.RootVisual, 0, nil).Check(); err != nil {
		t.Fatal(err)
	}
	go func() {
		for {
			ev, err := x.WaitForEvent()
			if ev == nil && err == nil {
				return
			}
			if r, ok := ev.(xproto.SelectionRequestEvent); ok {
				o.reqs <- r
			}
		}
	}()
	return o
}

func (o *owner) atom(name string) xproto.Atom {
	r, err := xproto.InternAtom(o.x, false, uint16(len(name)), name).Reply()
	if err != nil {
		return 0 // connection closed at test end; may run on a helper goroutine, so no t.Fatal
	}
	return r.Atom
}

func (o *owner) sync() { xproto.GetInputFocus(o.x).Reply() }

// take makes o the CLIPBOARD owner, i.e. a new copy.
func (o *owner) take() {
	xproto.SetSelectionOwner(o.x, o.win, o.atom("CLIPBOARD"), xproto.TimeCurrentTime)
	o.sync()
}

func (o *owner) next(what string) xproto.SelectionRequestEvent {
	select {
	case r := <-o.reqs:
		return r
	case <-time.After(2 * time.Second):
		o.t.Fatalf("no %s request", what)
		return xproto.SelectionRequestEvent{}
	}
}

func (o *owner) replyTargets(r xproto.SelectionRequestEvent, names ...string) {
	data := make([]byte, 4*len(names))
	for i, n := range names {
		xgb.Put32(data[4*i:], uint32(o.atom(n)))
	}
	o.reply(r, xproto.AtomAtom, 32, data)
}

func (o *owner) replyText(r xproto.SelectionRequestEvent, s string) {
	o.reply(r, o.atom("UTF8_STRING"), 8, []byte(s))
}

func (o *owner) reply(r xproto.SelectionRequestEvent, typ xproto.Atom, format byte, data []byte) {
	xproto.ChangeProperty(o.x, xproto.PropModeReplace, r.Requestor, r.Property, typ, format, uint32(len(data)*8/int(format)), data)
	ev := xproto.SelectionNotifyEvent{Time: r.Time, Requestor: r.Requestor, Selection: r.Selection, Target: r.Target, Property: r.Property}
	xproto.SendEvent(o.x, false, r.Requestor, 0, string(ev.Bytes()))
	o.sync()
}

func watchX(t *testing.T) <-chan Item {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	out := make(chan Item, 8)
	done := make(chan struct{})
	go func() { Watch(ctx, out); close(done) }()
	t.Cleanup(func() { cancel(); <-done })
	time.Sleep(200 * time.Millisecond) // let Watch select XFixes input
	return out
}

func TestSecretCopiedDuringReadIsDropped(t *testing.T) {
	startX(t)
	out := watchX(t)
	a, b := newOwner(t), newOwner(t)
	targets := b.atom("TARGETS")
	go func() { // b: a password manager copy, served by whatever the bridge has now
		for r := range b.reqs {
			if r.Target == targets {
				b.replyTargets(r, "TARGETS", "UTF8_STRING", secretHint)
			} else {
				b.replyText(r, "hunter2")
			}
		}
	}()
	a.take()
	a.replyTargets(a.next("A TARGETS"), "TARGETS", "UTF8_STRING")
	r := a.next("A text") // the text request for copy A...
	b.take()              // ...overtaken by a password copy before A answers
	a.replyText(r, "hunter2")
	select {
	case it := <-out:
		t.Fatalf("got %q: a copy overtaken by a secret one must be dropped", it.Text)
	case <-time.After(500 * time.Millisecond):
	}
}

func TestLateReplyFromAbandonedCopy(t *testing.T) {
	startX(t)
	timeout = 300 * time.Millisecond
	t.Cleanup(func() { timeout = 2 * time.Second })
	out := watchX(t)
	a, b := newOwner(t), newOwner(t)
	a.take()
	a.replyTargets(a.next("A TARGETS"), "TARGETS", "UTF8_STRING")
	stale := a.next("A text")          // never answered in time
	time.Sleep(400 * time.Millisecond) // Watch gives up on copy A
	b.take()
	rt := b.next("B TARGETS")
	a.replyText(stale, "stale") // A's reply arrives late, while B is being read
	b.replyTargets(rt, "TARGETS", "UTF8_STRING")
	b.replyText(b.next("B text"), "fresh")
	select {
	case it := <-out:
		if it.Text != "fresh" {
			t.Fatalf("got %q, want fresh", it.Text)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("copy B was lost")
	}
}
