package config

import (
	"path/filepath"
	"testing"
)

// The documented example must stay loadable and valid.
func TestExampleConfig(t *testing.T) {
	c, err := Load(filepath.Join("..", "..", "config.example.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	d := Default()
	d.Soloist.DeviceName = c.Soloist.DeviceName
	if c != d {
		t.Errorf("example differs from defaults:\n got %+v\nwant %+v", c, d)
	}
}
