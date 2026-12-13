package ui

import "strings"

// PreviewText is the first non-blank line of s, trimmed and cut to max runes with "…".
func PreviewText(s string, max int) string {
	for line := range strings.Lines(s) {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if r := []rune(line); len(r) > max {
			return string(r[:max]) + "…"
		}
		return line
	}
	return ""
}
