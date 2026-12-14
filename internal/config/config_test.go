package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoad(t *testing.T) {
	with := func(change func(*Config)) Config {
		c := Default()
		change(&c)
		return c
	}
	cases := map[string]struct {
		file    string
		want    Config
		wantErr bool
	}{
		"one switch":         {`{"clipboard":false}`, with(func(c *Config) { c.Clipboard = false }), false},
		"unknown position":   {`{"position":"middle","offsetX":50}`, with(func(c *Config) { c.OffsetX = 50 }), false},
		"negative from side": {`{"position":"top-left","offsetX":-5}`, with(func(c *Config) { c.Position = "top-left" }), false},
		"negative centre":    {`{"offsetX":-5}`, with(func(c *Config) { c.OffsetX = -5 }), false},
		"too far":            {`{"offsetX":1001,"offsetY":201}`, Default(), false},
		"cut short":          {`{"media":`, Default(), true},
		"wrong type":         {`{"clock":false,"media":"yes"}`, Default(), true},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.json")
			if err := os.WriteFile(path, []byte(c.file), 0o644); err != nil {
				t.Fatal(err)
			}
			got, err := Load(path)
			if got != c.want || (err != nil) != c.wantErr {
				t.Errorf("got %+v, %v; want %+v, error %v", got, err, c.want, c.wantErr)
			}
		})
	}
}

func TestLoadWithoutFile(t *testing.T) {
	want := Config{Media: true, Clock: true, Battery: true, Bluetooth: true, Screenshots: true,
		Clipboard: true, CopyText: true, Position: "top-center"}
	if got, err := Load(filepath.Join(t.TempDir(), "none", "config.json")); got != want || err != nil {
		t.Errorf("got %+v, %v", got, err)
	}
}

func TestSaveThenLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gopill", "config.json") // the folder doesn't exist yet
	want := Config{Position: "bottom-right", OffsetX: 37, OffsetY: 13}
	if err := Save(path, want); err != nil {
		t.Fatal(err)
	}
	if got, err := Load(path); got != want || err != nil {
		t.Errorf("got %+v, %v", got, err)
	}
	if files, _ := os.ReadDir(filepath.Dir(path)); len(files) != 1 {
		t.Errorf("left behind: %v", files)
	}
}
