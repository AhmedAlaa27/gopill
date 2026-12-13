package ui

import (
	"testing"
	"time"
)

func TestSeekAt(t *testing.T) {
	const l = 200 * time.Second
	cases := []struct {
		x, w int
		want time.Duration
	}{
		{0, 100, 0},
		{50, 100, 100 * time.Second},
		{100, 100, l},
		{-5, 100, 0},
		{130, 100, l},
		{10, 0, 0},
	}
	for _, c := range cases {
		if got := seekAt(c.x, c.w, l); got != c.want {
			t.Errorf("seekAt(%d, %d) = %v, want %v", c.x, c.w, got, c.want)
		}
	}
}
