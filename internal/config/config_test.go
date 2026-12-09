package config

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGlobalConfigRoundTrip(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")

	cfg := DefaultGlobalConfig()
	cfg.Devices["desktop"] = Device{
		SSH:     []string{"user@desktop.local"},
		WorkDir: "/tmp/microcompute-jobs",
		Tags:    []string{"gpu", "x86_64"},
	}

	require.NoError(t, SaveGlobal(cfgPath, cfg))

	loaded, exists, err := LoadGlobal(cfgPath)
	require.NoError(t, err)
	assert.True(t, exists)
	assert.Equal(t, 1, loaded.Version)
	assert.Equal(t, []string{"user@desktop.local"}, loaded.Devices["desktop"].SSH)
	assert.Equal(t, 1.15, loaded.Defaults.MinSpeedupRatio)
}

func TestGlobalConfigValidation(t *testing.T) {
	cfg := DefaultGlobalConfig()
	cfg.Defaults.MinSpeedupRatio = 0.5
	assert.Error(t, cfg.Validate())

	cfg = DefaultGlobalConfig()
	cfg.Defaults.LocalFallback = LocalFallbackMode("bogus")
	assert.Error(t, cfg.Validate())

	cfg = DefaultGlobalConfig()
	cfg.Defaults.ProbeTimeout = -time.Second
	assert.Error(t, cfg.Validate())

	cfg = DefaultGlobalConfig()
	cfg.Devices["bad/name"] = Device{SSH: []string{"user@host"}}
	assert.Error(t, cfg.Validate())

	cfg = DefaultGlobalConfig()
	cfg.Devices["desktop"] = Device{}
	assert.Error(t, cfg.Validate())
}
