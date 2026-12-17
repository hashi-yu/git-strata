package model

import (
	"testing"
	"time"
)

func TestValidate(t *testing.T) {
	if err := DefaultConfig().Validate(); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*Config){
		"theme":   func(c *Config) { c.Theme = "bad" },
		"diorama": func(c *Config) { c.Diorama = "" },
		"as-of":   func(c *Config) { c.AsOf = "2026-13-01" },
		"repo":    func(c *Config) { c.Repo = "" },
		"files":   func(c *Config) { c.MaxFiles = -1 },
		"workers": func(c *Config) { c.Workers = 0 },
		"max-kb":  func(c *Config) { c.MaxFileKB = 0 },
		"width":   func(c *Config) { c.Width = 0 },
	} {
		c := DefaultConfig()
		change(&c)
		if c.Validate() == nil {
			t.Errorf("accepted an invalid %s", name)
		}
	}
}

func TestAsOf(t *testing.T) {
	now := time.Date(2026, 12, 17, 3, 0, 0, 0, time.FixedZone("JST", 9*3600))
	head := time.Date(2025, 4, 18, 23, 59, 0, 0, time.UTC)
	for in, want := range map[AsOf]string{"": "2026-12-16", "today": "2026-12-16", "head": "2025-04-18", "2024-02-29": "2024-02-29"} {
		got, err := in.Resolve(now, head)
		if err != nil || got.Format(time.RFC3339) != want+"T00:00:00Z" {
			t.Errorf("%q: %v %v", in, got, err)
		}
	}
	for _, bad := range []AsOf{"yesterday", "2025-02-30", "2025-2-3", "HEAD"} {
		if _, err := bad.Resolve(now, head); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}
