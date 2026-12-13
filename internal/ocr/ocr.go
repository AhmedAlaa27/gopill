// Package ocr reads the text in an image with the tesseract program.
package ocr

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// Available reports whether tesseract is installed.
func Available() bool {
	_, err := exec.LookPath("tesseract")
	return err == nil
}

// Text returns the text in an encoded image, "" if there is none, in any installed language.
func Text(ctx context.Context, img []byte) (string, error) {
	list, err := run(ctx, nil, "--list-langs")
	if err != nil {
		return "", err
	}
	l := langs(list)
	if l == "" {
		return "", errors.New("ocr: no tesseract languages installed")
	}
	out, err := run(ctx, img, "stdin", "stdout", "-l", l)
	return strings.TrimSpace(out), err
}

// langs turns --list-langs output into an -l argument; osd only detects orientation.
func langs(list string) string {
	var ls []string
	_, rest, _ := strings.Cut(list, "\n") // the first line is a heading
	for l := range strings.Lines(rest) {
		if l = strings.TrimSpace(l); l != "" && l != "osd" {
			ls = append(ls, l)
		}
	}
	return strings.Join(ls, "+")
}

func run(ctx context.Context, stdin []byte, args ...string) (string, error) {
	var out, msg bytes.Buffer
	cmd := exec.CommandContext(ctx, "tesseract", args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = bytes.NewReader(stdin), &out, &msg
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("ocr: tesseract: %w: %s", err, strings.TrimSpace(msg.String()))
	}
	return out.String(), nil
}
