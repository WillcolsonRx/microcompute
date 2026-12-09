package cli

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func runCLI(t *testing.T, home string, args ...string) (string, string, error) {
	t.Helper()
	t.Setenv("MICROCOMPUTE_HOME", home)
	t.Setenv("MICROCOMPUTE_CONFIG", filepath.Join(home, "config.yaml"))
	flagConfig = ""
	flagJSON = false

	cmd := NewRootCmd()
	var outBuf, errBuf bytes.Buffer
	cmd.SetOut(&outBuf)
	cmd.SetErr(&errBuf)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return outBuf.String(), errBuf.String(), err
}

func TestCLIEndToEndWorkflow(t *testing.T) {
	home := filepath.Join(t.TempDir(), "mc-home")

	out, _, err := runCLI(t, home, "init")
	require.NoError(t, err)
	assert.Contains(t, out, "Initialized MicroCompute config")

	out, _, err = runCLI(t, home, "device", "add", "desktop", "user@127.0.0.1", "--skip-probe")
	require.NoError(t, err)
	assert.Contains(t, out, "Registered device \"desktop\"")

	out, _, err = runCLI(t, home, "device", "remove", "desktop")
	require.NoError(t, err)
	assert.Contains(t, out, "Removed device \"desktop\"")

	out, _, err = runCLI(t, home, "--json", "devices")
	require.NoError(t, err)
	var devPayload map[string]any
	require.NoError(t, json.Unmarshal([]byte(out), &devPayload))
	assert.Contains(t, devPayload, "local")

	out, _, err = runCLI(t, home, "doctor")
	require.NoError(t, err)
	assert.Contains(t, out, "hardware-profiler")

	out, _, err = runCLI(t, home, "benchmark")
	require.NoError(t, err)
	assert.Contains(t, out, "local")

	var echoCmd []string
	if runtime.GOOS == "windows" {
		echoCmd = []string{"cmd", "/C", "echo", "cli-run-ok"}
	} else {
		echoCmd = []string{"echo", "cli-run-ok"}
	}

	planArgs := append([]string{"--json", "plan", "--"}, echoCmd...)
	out, _, err = runCLI(t, home, planArgs...)
	require.NoError(t, err)
	assert.Contains(t, out, `"selected_device": "local"`)

	runArgs := append([]string{"run", "--local", "--"}, echoCmd...)
	out, _, err = runCLI(t, home, runArgs...)
	require.NoError(t, err)
	assert.Contains(t, out, "cli-run-ok")

	out, _, err = runCLI(t, home, "stats")
	require.NoError(t, err)
	assert.Contains(t, out, "Total runs: 1")
}
