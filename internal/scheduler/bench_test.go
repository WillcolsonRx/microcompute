package scheduler

import (
	"testing"
	"time"

	"github.com/microcompute/microcompute/internal/network"
	"github.com/microcompute/microcompute/internal/profiler"
)

func BenchmarkDecide(b *testing.B) {
	local := CandidateDevice{
		Profile: profiler.DeviceProfile{
			Name: "local", IsLocal: true, Available: true,
			CPUCores: 4, CPUUsagePct: ptrF(45), RAMTotalMB: 16384, RAMAvailableMB: 8192,
		},
	}
	remotes := []CandidateDevice{
		{
			Profile: profiler.DeviceProfile{Name: "desktop", Available: true, CPUCores: 16, CPUUsagePct: ptrF(5), RAMTotalMB: 65536, RAMAvailableMB: 48000},
			Network: network.Metrics{Latency: 2 * time.Millisecond, LatencyKnown: true, UploadBytesPerSec: 100 * 1024 * 1024, DownloadBytesPerSec: 100 * 1024 * 1024, BandwidthKnown: true},
		},
		{
			Profile: profiler.DeviceProfile{Name: "nas", Available: true, CPUCores: 8, CPUUsagePct: ptrF(20), RAMTotalMB: 32768, RAMAvailableMB: 20000},
			Network: network.Metrics{Latency: 15 * time.Millisecond, LatencyKnown: true, UploadBytesPerSec: 10 * 1024 * 1024, DownloadBytesPerSec: 10 * 1024 * 1024, BandwidthKnown: true},
		},
	}
	spec := WorkloadSpec{
		Command:              []string{"ffmpeg", "-i", "in.mp4", "out.mp4"},
		InputBytes:           20 * 1024 * 1024,
		EstimatedOutputBytes: 10 * 1024 * 1024,
	}
	policy := Policy{MinSpeedupRatio: 1.15, MinBenefit: 500 * time.Millisecond}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = Decide(spec, local, remotes, policy)
	}
}
