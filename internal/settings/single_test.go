package settings

import (
	"fmt"
	"os"
	"testing"
	"time"
)

// Two windows would each hold their own copy of the settings, and saving one undoes the other.
func TestOnlyOneWindow(t *testing.T) {
	name := fmt.Sprintf("@gopill-test-%d", os.Getpid())
	again := make(chan struct{}, 1)
	if !first(name, func() { again <- struct{}{} }) {
		t.Fatal("the first was turned away")
	}
	for range 2 {
		if first(name, func() { t.Error("the wrong one was told") }) {
			t.Fatal("opened twice")
		}
		select {
		case <-again:
		case <-time.After(time.Second):
			t.Fatal("the first wasn't told")
		}
	}
}

// A name that can't be used must not keep the window from opening.
func TestOpensWithoutSocket(t *testing.T) {
	if !first("/nonexistent/dir/socket", func() {}) {
		t.Error("didn't open")
	}
}
