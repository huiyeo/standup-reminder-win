package config

import (
	"path/filepath"
	"testing"
)

func TestLoadAndSave(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "StandUpReminder", "config.json")

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load default failed: %v", err)
	}
	if cfg.SitMinutes != 45 || cfg.StandMinutes != 5 || cfg.SnoozeMinutes != 10 || !cfg.SoundEnabled {
		t.Fatalf("unexpected default config: %+v", cfg)
	}

	cfg.SitMinutes = 60
	cfg.StandMinutes = 8
	cfg.SoundEnabled = false
	if err := Save(path, cfg); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	reloaded, err := Load(path)
	if err != nil {
		t.Fatalf("Reload failed: %v", err)
	}
	if reloaded.SitMinutes != 60 || reloaded.StandMinutes != 8 || reloaded.SoundEnabled {
		t.Fatalf("unexpected reloaded config: %+v", reloaded)
	}
}

func TestNormalizeBounds(t *testing.T) {
	cfg := Config{
		SitMinutes:       -5,
		StandMinutes:     999,
		SnoozeMinutes:    0,
		NagMinutes:       0,
		IdlePauseSeconds: 5,
	}
	cfg.Normalize()
	if cfg.SitMinutes != 45 || cfg.StandMinutes != 60 || cfg.SnoozeMinutes != 10 || cfg.NagMinutes != 5 || cfg.IdlePauseSeconds != 60 {
		t.Fatalf("unexpected normalized config: %+v", cfg)
	}
}
