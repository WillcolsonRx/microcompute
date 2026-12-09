package doctor

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/microcompute/microcompute/internal/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRunDiagnostics(t *testing.T) {
	cfgPath := filepath.Join(t.TempDir(), "config.yaml")
	cfg := config.DefaultGlobalConfig()
	require.NoError(t, config.SaveGlobal(cfgPath, cfg))

	results := RunDiagnostics(context.Background(), cfgPath, nil)
	require.NotEmpty(t, results)

	var sawConfig, sawLocal bool
	for _, r := range results {
		if r.Name == "global-config" {
			sawConfig = true
			assert.Equal(t, StatusPass, r.Status)
		}
		if r.Name == "hardware-profiler" {
			sawLocal = true
			assert.Equal(t, StatusPass, r.Status)
		}
	}
	assert.True(t, sawConfig)
	assert.True(t, sawLocal)
}
