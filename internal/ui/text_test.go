package ui

import (
	"strings"
	"testing"
)

func TestPreviewText(t *testing.T) {
	cases := map[string]string{
		"":                      "",
		"  \n\t ":               "",
		"\n\n  hello\nworld":    "hello",
		strings.Repeat("a", 61): strings.Repeat("a", 60) + "…",
		strings.Repeat("é", 60): strings.Repeat("é", 60),
	}
	for in, want := range cases {
		if got := PreviewText(in, 60); got != want {
			t.Errorf("PreviewText(%q) = %q, want %q", in, got, want)
		}
	}
}
