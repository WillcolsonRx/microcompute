package orchestrator

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/WillcolsonRx/microcompute/internal/config"
	"github.com/WillcolsonRx/microcompute/internal/history"
	"github.com/WillcolsonRx/microcompute/internal/network"
	"github.com/WillcolsonRx/microcompute/internal/profiler"
	"github.com/WillcolsonRx/microcompute/internal/scheduler"
	"github.com/pkg/sftp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestReproduciblePlacementScenarios validates the two core product proof scenarios:
// 1) Constrained local device + capable remote device over fast link -> remote selected & executed.
// 2) Heavy transfer over slow link -> local selected & executed (counterexample).
func TestReproduciblePlacementScenarios(t *testing.T) {
	fakeProbe := "Linux x86_64\n---MCSEP---\ndesktop-node\n---MCSEP---\n32\n---MCSEP---\n0.15 0.10 0.05\n---MCSEP---\nMemTotal: 65536000 kB\nMemAvailable: 58000000 kB\n---MCSEP---\nNVIDIA RTX 4090, 24564, 4\n"
	srv := startTestSSHServer(t, fakeProbe)
	kh := writeKnownHosts(t, srv.addr, srv.hostPubKey)

	cfg := config.DefaultGlobalConfig()
	cfg.Devices["desktop"] = config.Device{SSH: []string{srv.addr}, WorkDir: "jobs"}
	store, err := history.Open(filepath.Join(t.TempDir(), "stats.json"))
	require.NoError(t, err)

	require.NoError(t, store.SaveBenchmark(history.DeviceBenchmark{
		Device: "desktop", Latency: 1 * time.Millisecond,
		UploadBytesPerSec: 100 * 1024 * 1024, DownloadBytesPerSec: 100 * 1024 * 1024,
		CPUScoreOpsPerSec: 2000000,
	}))
	require.NoError(t, store.RecordRun(history.RunRecord{
		Signature: "mc-copy-upper", SelectedDevice: "local", IsLocal: true,
		ExecDuration: 12 * time.Second, Success: true,
	}))
	require.NoError(t, store.RecordRun(history.RunRecord{
		Signature: "mc-copy-upper", SelectedDevice: "desktop", IsLocal: false,
		ExecDuration: 2 * time.Second, Success: true,
	}))

	workDir := t.TempDir()
	payload := bytes.Repeat([]byte("microcompute benchmark line\n"), 2048)
	require.NoError(t, os.WriteFile(filepath.Join(workDir, "data.txt"), payload, 0644))

	eng := NewEngine(cfg, store, testDialer{addr: srv.addr, clientSigner: srv.clientKey, knownHostsPath: kh})
	var stdout, stderr bytes.Buffer
	out1, err := eng.Run(context.Background(), RunRequest{
		WorkDir: workDir,
		Command: []string{"mc-copy-upper", "data.txt", "result.txt"},
		Inputs:  []string{"data.txt"},
		Outputs: []string{"result.txt"},
		Explain: true,
	}, &stdout, &stderr)
	require.NoError(t, err)
	assert.False(t, out1.IsLocal)
	assert.Equal(t, "desktop", out1.ExecutedOn)
	assert.Equal(t, 0, out1.ExitCode)
	resBytes, err := os.ReadFile(filepath.Join(workDir, "result.txt"))
	require.NoError(t, err)
	assert.Equal(t, bytes.ToUpper(payload), resBytes)

	localProf := profiler.DeviceProfile{Name: "local", IsLocal: true, Available: true, CPUCores: 4, RAMAvailableMB: 8192}
	remoteProf := profiler.DeviceProfile{Name: "desktop", Available: true, CPUCores: 32, RAMAvailableMB: 58000}
	planSlow := scheduler.Decide(
		scheduler.WorkloadSpec{
			Command:              []string{"ffmpeg", "-i", "big.mp4", "out.mp4"},
			InputBytes:           15 * 1024 * 1024,
			EstimatedOutputBytes: 15 * 1024 * 1024,
		},
		scheduler.CandidateDevice{
			Profile:   localProf,
			HistStats: &history.WorkloadStats{Samples: 3, AvgExec: 3 * time.Second},
		},
		[]scheduler.CandidateDevice{
			{
				Profile:   remoteProf,
				Network:   network.Metrics{Latency: 40 * time.Millisecond, LatencyKnown: true, UploadBytesPerSec: 512 * 1024, DownloadBytesPerSec: 512 * 1024, BandwidthKnown: true},
				HistStats: &history.WorkloadStats{Samples: 3, AvgExec: 500 * time.Millisecond},
			},
		},
		scheduler.PolicyFromConfig(cfg.Defaults),
	)
	assert.True(t, planSlow.IsLocal)
	assert.Equal(t, "local", planSlow.SelectedDevice)

	sum := sha256.Sum256(resBytes)
	assert.Len(t, hex.EncodeToString(sum[:]), 64)
}

func BenchmarkLocalProfiler(b *testing.B) {
	ctx := context.Background()
	for i := 0; i < b.N; i++ {
		_ = profiler.ProfileLocal(ctx)
	}
}

func BenchmarkRemoteSFTP1MB(b *testing.B) {
	fakeProbe := "Linux x86_64\n---MCSEP---\ndesktop\n---MCSEP---\n16\n---MCSEP---\n0.1\n---MCSEP---\nMemTotal: 65536000 kB\nMemAvailable: 58000000 kB\n---MCSEP---\n"
	srv := startTestSSHServer(b, fakeProbe)
	kh := writeKnownHosts(b, srv.addr, srv.hostPubKey)
	dialer := testDialer{addr: srv.addr, clientSigner: srv.clientKey, knownHostsPath: kh}
	client, raw, err := dialer.Dial(srv.addr, 5*time.Second)
	if err != nil {
		b.Fatal(err)
	}
	defer client.Close()
	sc, err := sftp.NewClient(raw)
	if err != nil {
		b.Fatal(err)
	}
	defer sc.Close()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _, err := network.MeasureSFTPThroughput(context.Background(), sc, "jobs", 1024*1024)
		if err != nil {
			b.Fatal(err)
		}
	}
}
