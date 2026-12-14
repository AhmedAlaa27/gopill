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
	OffsetX     int    `json:"offsetX"` // px away from the chosen side, or right of centre
	OffsetY     int    `json:"offsetY"` // px away from the top or bottom edge
}

// MaxX and MaxY are the largest offsets.
const MaxX, MaxY = 1000, 200

var positions = []string{"top-left", "top-center", "top-right", "bottom-left", "bottom-center", "bottom-right"}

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

// XRange is the allowed OffsetX at position: either way from the centre, only inwards from a side.
func XRange(position string) (lo, hi int) {
	if strings.HasSuffix(position, "-center") {
		return -MaxX, MaxX
	}
	return 0, MaxX
}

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
