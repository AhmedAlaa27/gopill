package clip

import (
	"testing"
	"time"
)

func TestCopiesCountsSecrets(t *testing.T) {
	startX(t)
	out := watchX(t)
	o := newOwner(t)
	before := Copies()
	o.take()
	o.replyTargets(o.next("TARGETS"), "TARGETS", "UTF8_STRING", secretHint)
	if got := Copies() - before; got != 1 {
		t.Fatalf("counted %d changes, want 1", got)
	}
	select {
	case it := <-out:
		t.Fatalf("secret copy was reported: %q", it.Text)
	case <-time.After(300 * time.Millisecond):
	}
}
