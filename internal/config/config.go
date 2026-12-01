package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"
)

// Config holds user-configurable parameters persisted in config.json.
type Config struct {
	SitMinutes       int  `json:"sit_minutes"`
	StandMinutes     int  `json:"stand_minutes"`
	SnoozeMinutes    int  `json:"snooze_minutes"`
	NagMinutes       int  `json:"nag_minutes"`
	IdlePauseSeconds int  `json:"idle_pause_seconds"`
	SoundEnabled     bool `json:"sound_enabled"`
}

// Default returns the out-of-the-box configuration agreed upon with the user.
func Default() Config {
	return Config{
		SitMinutes:       45,
		StandMinutes:     5,
		SnoozeMinutes:    10,
		NagMinutes:       5,
		IdlePauseSeconds: 60,
		SoundEnabled:     true,
	}
}

// Normalize clamps out-of-range values to safe bounds.
func (c *Config) Normalize() {
	if c.SitMinutes < 1 {
		c.SitMinutes = 45
	} else if c.SitMinutes > 240 {
		c.SitMinutes = 240
	}
	if c.StandMinutes < 1 {
		c.StandMinutes = 5
	} else if c.StandMinutes > 60 {
		c.StandMinutes = 60
	}
	if c.SnoozeMinutes < 1 {
		c.SnoozeMinutes = 10
	} else if c.SnoozeMinutes > 60 {
		c.SnoozeMinutes = 60
	}
	if c.NagMinutes < 1 {
		c.NagMinutes = 5
	} else if c.NagMinutes > 60 {
		c.NagMinutes = 60
	}
	if c.IdlePauseSeconds < 15 {
		c.IdlePauseSeconds = 60
	} else if c.IdlePauseSeconds > 300 {
		c.IdlePauseSeconds = 300
	}
}

func (c Config) SitDuration() time.Duration    { return time.Duration(c.SitMinutes) * time.Minute }
func (c Config) StandDuration() time.Duration  { return time.Duration(c.StandMinutes) * time.Minute }
func (c Config) SnoozeDuration() time.Duration { return time.Duration(c.SnoozeMinutes) * time.Minute }
func (c Config) NagDuration() time.Duration    { return time.Duration(c.NagMinutes) * time.Minute }
func (c Config) IdlePauseDuration() time.Duration {
	return time.Duration(c.IdlePauseSeconds) * time.Second
}

// DefaultPath returns %APPDATA%\StandUpReminder\config.json on Windows
// (or os.UserConfigDir()/StandUpReminder/config.json on other platforms).
func DefaultPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "StandUpReminder", "config.json"), nil
}

// Load reads config from path. If the file does not exist, it writes and returns Default().
func Load(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			cfg := Default()
			_ = Save(path, cfg)
			return cfg, nil
		}
		return Default(), err
	}
	cfg := Default()
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Default(), err
	}
	cfg.Normalize()
	return cfg, nil
}

// Save atomically persists cfg to path with pretty JSON formatting.
func Save(path string, cfg Config) error {
	cfg.Normalize()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
