package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/WillcolsonRx/microcompute/internal/orchestrator"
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

func TestCompletionAndPresets(t *testing.T) {
	home := filepath.Join(t.TempDir(), "mc-home")
	out, _, err := runCLI(t, home, "completion", "bash")
	require.NoError(t, err)
	assert.Contains(t, out, "microcompute")

	out, _, err = runCLI(t, home, "completion", "powershell")
	require.NoError(t, err)
	assert.Contains(t, out, "Register-ArgumentCompleter")

	words, err := splitCommandWords(`ffmpeg -i "my clip.mp4" -c:v libx264 out.mp4`)
	require.NoError(t, err)
	assert.Equal(t, []string{"ffmpeg", "-i", "my clip.mp4", "-c:v", "libx264", "out.mp4"}, words)

	_, err = splitCommandWords(`echo "unterminated`)
	assert.Error(t, err)

	projDir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(projDir, ".microcompute.yaml"), []byte(`version: 1
devices:
  - desktop
workloads:
  transcode:
    command: ffmpeg -i input.mp4 output.mp4
    inputs: [input.mp4]
    outputs: [output.mp4]
    requires_gpu: true
    min_ram_gb: 4
`), 0644))

	resolved, err := applyProjectPreset(orchestrator.RunRequest{
		WorkDir: projDir,
		Command: []string{"transcode"},
	})
	require.NoError(t, err)
	assert.Equal(t, []string{"ffmpeg", "-i", "input.mp4", "output.mp4"}, resolved.Command)
	assert.Equal(t, []string{"input.mp4"}, resolved.Inputs)
	assert.Equal(t, []string{"output.mp4"}, resolved.Outputs)
	assert.True(t, resolved.RequiresGPU)
	assert.Equal(t, int64(4096), resolved.RequiredRAMMB)
	assert.Equal(t, []string{"desktop"}, resolved.AllowedDevices)
}
