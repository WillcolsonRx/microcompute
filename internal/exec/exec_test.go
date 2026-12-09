package exec

import (
	"bytes"
	"context"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildRemoteCommandEscaping(t *testing.T) {
	cmd := BuildRemoteCommand("/tmp/microcompute-jobs/job1", []string{
		"python3", "-c", "print('hello; rm -rf /')", "$(whoami)",
	})
	assert.Contains(t, cmd, "cd '/tmp/microcompute-jobs/job1' && ")
	assert.Contains(t, cmd, "'python3'")
	assert.Contains(t, cmd, "'$(whoami)'")
	assert.NotContains(t, cmd, " && rm ")
}

func TestRunLocalPreservesExitCodeAndCancels(t *testing.T) {
	var stdout, stderr bytes.Buffer
	var argv []string
	if runtime.GOOS == "windows" {
		argv = []string{"cmd", "/C", "echo hello && exit /B 7"}
	} else {
		argv = []string{"sh", "-c", "echo hello; exit 7"}
	}
	code, dur, err := RunLocal(context.Background(), argv, t.TempDir(), &stdout, &stderr)
	require.NoError(t, err)
	assert.Equal(t, 7, code)
	assert.Greater(t, dur, time.Duration(0))
	assert.Contains(t, stdout.String(), "hello")

	// Cancellation test
	ctx, cancel := context.WithTimeout(context.Background(), 80*time.Millisecond)
	defer cancel()
	var sleepArgv []string
	if runtime.GOOS == "windows" {
		sleepArgv = []string{"powershell", "-NoProfile", "-Command", "Start-Sleep -Seconds 5"}
	} else {
		sleepArgv = []string{"sleep", "5"}
	}
	code, _, err = RunLocal(ctx, sleepArgv, t.TempDir(), &stdout, &stderr)
	assert.Error(t, err)
	assert.Equal(t, 130, code)
}
