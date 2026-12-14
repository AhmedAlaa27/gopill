package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadSide(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	for file, wantX := range map[string]int{
		`{"position":"middle-left","offsetX":-500}`: -500,
		`{"position":"middle-left","offsetX":501}`:  0,
	} {
		if err := os.WriteFile(path, []byte(file), 0o644); err != nil {
			t.Fatal(err)
		}
		if c, err := Load(path); err != nil || c.Position != "middle-left" || c.OffsetX != wantX {
			t.Errorf("%s: %+v, %v", file, c, err)
		}
	}
}
