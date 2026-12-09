package history

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStoreRoundTripAndLookup(t *testing.T) {
	path := filepath.Join(t.TempDir(), "stats.json")
	store, err := Open(path)
	require.NoError(t, err)

	require.NoError(t, store.SaveBenchmark(DeviceBenchmark{
		Device:            "desktop",
		CPUScoreOpsPerSec: 120000,
		UploadBytesPerSec: 50_000_000,
	}))

	require.NoError(t, store.RecordRun(RunRecord{
		ID:             "r1",
		Command:        []string{"ffmpeg", "-i", "in.mp4", "out.mp4"},
		SelectedDevice: "desktop",
		ExecDuration:   4 * time.Second,
		Success:        true,
	}))
	require.NoError(t, store.RecordRun(RunRecord{
		ID:             "r2",
		Command:        []string{"ffmpeg", "-i", "in2.mp4", "out2.mp4"},
		SelectedDevice: "desktop",
		ExecDuration:   6 * time.Second,
		Success:        true,
	}))

	reopened, err := Open(path)
	require.NoError(t, err)

	b, ok := reopened.GetBenchmark("desktop")
	require.True(t, ok)
	assert.Equal(t, 120000.0, b.CPUScoreOpsPerSec)

	ws, ok := reopened.LookupWorkload("ffmpeg", "desktop")
	require.True(t, ok)
	assert.Equal(t, 2, ws.Samples)
	assert.Equal(t, 5*time.Second, ws.AvgExec)

	_, ok = reopened.LookupWorkload("ffmpeg", "unknown-host")
	assert.False(t, ok)

	sum := reopened.Summarize(10)
	assert.Equal(t, 2, sum.TotalRuns)
	assert.Equal(t, 2, sum.RemoteRuns)
}
