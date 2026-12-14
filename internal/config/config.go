// Package config is the user's settings, kept in one JSON file.
package config

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Config is which features are on and where the pill sits.
type Config struct {
	Media       bool   `json:"media"`
	Clock       bool   `json:"clock"`
	Battery     bool   `json:"battery"`
	Bluetooth   bool   `json:"bluetooth"`
	Screenshots bool   `json:"screenshots"`
	Clipboard   bool   `json:"clipboard"`
	CopyText    bool   `json:"copyText"`
	Position    string `json:"position"`
	OffsetX     int    `json:"offsetX"` // px away from the chosen side, or right of centre; down if halfway down a side
	OffsetY     int    `json:"offsetY"` // px away from the edge the pill sits at
}

// MaxX and MaxY are the largest offsets; MaxSide is MaxX for up and down a side.
const MaxX, MaxSide, MaxY = 1000, 500, 200

var positions = []string{"top-left", "top-center", "top-right", "middle-left", "middle-right",
	"bottom-left", "bottom-center", "bottom-right"}

// Default is everything on, at the top centre.
func Default() Config {
	return Config{Media: true, Clock: true, Battery: true, Bluetooth: true, Screenshots: true,
		Clipboard: true, CopyText: true, Position: "top-center"}
}

// Path is where the settings are kept.
func Path() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "gopill", "config.json"), nil
}

// XRange is the allowed OffsetX at position: either way from the middle, only inwards from a corner.
func XRange(position string) (lo, hi int) {
	switch {
	case OnSide(position):
		return -MaxSide, MaxSide
	case strings.HasSuffix(position, "-center"):
		return -MaxX, MaxX
	}
	return 0, MaxX
}

// OnSide reports whether position is halfway down the left or right edge.
func OnSide(position string) bool { return strings.HasPrefix(position, "middle-") }

// Load reads the settings at path. Missing or unusable values take their default. Without a file
// that is all of them; if the file can't be read or parsed it is too, with an error.
func Load(path string) (Config, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Default(), nil
	}
	if err != nil {
		return Default(), err
	}
	c := Default()
	if err := json.Unmarshal(b, &c); err != nil {
		return Default(), err
	}
	if !slices.Contains(positions, c.Position) {
		log.Printf("settings: unknown position %q", c.Position)
		c.Position = Default().Position
	}
	if lo, hi := XRange(c.Position); c.OffsetX < lo || c.OffsetX > hi {
		log.Printf("settings: offsetX %d is not in %d to %d", c.OffsetX, lo, hi)
		c.OffsetX = 0
	}
	if c.OffsetY < 0 || c.OffsetY > MaxY {
		log.Printf("settings: offsetY %d is not in 0 to %d", c.OffsetY, MaxY)
		c.OffsetY = 0
	}
	return c, nil
}

// Save writes c to path in one step, so a reader never sees half a file.
func Save(path string, c Config) error {
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".config-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name()) // fails harmlessly once renamed
	_, err = f.Write(append(b, '\n'))
	if err := errors.Join(err, f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
