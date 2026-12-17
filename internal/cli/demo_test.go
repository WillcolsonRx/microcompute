package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDemoWithNoConfig(t *testing.T) {
	home := filepath.Join(t.TempDir(), "unused-home")
	out, stderr, err := runCLI(t, home, "demo")
	require.NoError(t, err)
	assert.Empty(t, stderr)
	assert.Contains(t, out, "simulated inputs, not benchmarks")
	assert.Contains(t, out, "Small files on a fast LAN → desktop")
	assert.Contains(t, out, "Large files on a slow link → local")
	_, err = os.Stat(home)
	assert.True(t, os.IsNotExist(err), "demo must not create a config directory")
}

func TestDemoJSON(t *testing.T) {
	out, _, err := runCLI(t, t.TempDir(), "--json", "demo")
	require.NoError(t, err)
	var payload struct {
		Simulated bool         `json:"simulated"`
		Scenarios []demoResult `json:"scenarios"`
	}
	require.NoError(t, json.Unmarshal([]byte(out), &payload))
	assert.True(t, payload.Simulated)
	require.Len(t, payload.Scenarios, 2)
	fast, slow := payload.Scenarios[0], payload.Scenarios[1]
	assert.Equal(t, "desktop", fast.SelectedDevice)
	assert.Less(t, fast.DesktopSeconds, fast.LocalSeconds)
	assert.Equal(t, "local", slow.SelectedDevice)
	assert.Greater(t, slow.DesktopSeconds, slow.LocalSeconds)
	assert.Greater(t, slow.TransferSeconds, slow.LocalSeconds)
}
