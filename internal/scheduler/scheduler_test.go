package scheduler

import (
	"testing"
	"time"

	"github.com/microcompute/microcompute/internal/history"
	"github.com/microcompute/microcompute/internal/network"
	"github.com/microcompute/microcompute/internal/profiler"
	"github.com/stretchr/testify/assert"
)

func ptrF(v float64) *float64 { return &v }

func TestDecideSelectsPowerfulRemote(t *testing.T) {
	local := CandidateDevice{
		Profile: profiler.DeviceProfile{
			Name: "local", IsLocal: true, Available: true,
			CPUCores: 4, CPUUsagePct: ptrF(60), RAMTotalMB: 8192, RAMAvailableMB: 4096,
		},
	}
	remote := CandidateDevice{
		Profile: profiler.DeviceProfile{
			Name: "desktop", Available: true,
			CPUCores: 16, CPUUsagePct: ptrF(5), RAMTotalMB: 65536, RAMAvailableMB: 48000,
		},
		Network: network.Metrics{
			Latency: 2 * time.Millisecond, LatencyKnown: true,
			UploadBytesPerSec: 100 * 1024 * 1024, DownloadBytesPerSec: 100 * 1024 * 1024, BandwidthKnown: true,
		},
	}
	spec := WorkloadSpec{
		Command:              []string{"ffmpeg", "-i", "clip.mp4", "out.mp4"},
		InputBytes:           20 * 1024 * 1024,
		EstimatedOutputBytes: 10 * 1024 * 1024,
	}

	plan := Decide(spec, local, []CandidateDevice{remote}, Policy{MinSpeedupRatio: 1.15, MinBenefit: 500 * time.Millisecond})
	assert.False(t, plan.IsLocal)
	assert.Equal(t, "desktop", plan.SelectedDevice)
	assert.Greater(t, plan.SpeedupRatio, 1.15)
}

func TestDecideCounterexampleSlowNetworkPrefersLocal(t *testing.T) {
	local := CandidateDevice{
		Profile: profiler.DeviceProfile{
			Name: "local", IsLocal: true, Available: true,
			CPUCores: 4, CPUUsagePct: ptrF(10), RAMTotalMB: 16384, RAMAvailableMB: 8192,
		},
		HistStats: &history.WorkloadStats{Samples: 3, AvgExec: 3 * time.Second},
	}
	remote := CandidateDevice{
		Profile: profiler.DeviceProfile{
			Name: "desktop", Available: true,
			CPUCores: 16, CPUUsagePct: ptrF(5), RAMTotalMB: 65536, RAMAvailableMB: 48000,
		},
		Network: network.Metrics{
			Latency: 45 * time.Millisecond, LatencyKnown: true,
			UploadBytesPerSec: 2 * 1024 * 1024, DownloadBytesPerSec: 2 * 1024 * 1024, BandwidthKnown: true,
		},
		HistStats: &history.WorkloadStats{Samples: 3, AvgExec: 1 * time.Second},
	}
	spec := WorkloadSpec{
		Command:              []string{"ffmpeg", "-i", "big.mp4", "out.mp4"},
		InputBytes:           50 * 1024 * 1024,
		EstimatedOutputBytes: 50 * 1024 * 1024,
	}

	plan := Decide(spec, local, []CandidateDevice{remote}, Policy{MinSpeedupRatio: 1.15, MinBenefit: 500 * time.Millisecond})
	assert.True(t, plan.IsLocal)
	assert.Equal(t, "local", plan.SelectedDevice)
	assert.Contains(t, plan.Reason, "transfer")
}

func TestDecideRejectsInsufficientRAMAndUnreachable(t *testing.T) {
	local := CandidateDevice{
		Profile: profiler.DeviceProfile{
			Name: "local", IsLocal: true, Available: true,
			CPUCores: 4, RAMTotalMB: 16384, RAMAvailableMB: 12000,
		},
	}
	smallRemote := CandidateDevice{
		Profile: profiler.DeviceProfile{
			Name: "pi", Available: true, CPUCores: 4, RAMTotalMB: 2048, RAMAvailableMB: 1024,
		},
	}
	downRemote := CandidateDevice{
		Profile: profiler.DeviceProfile{
			Name: "offline-box", Available: false, Error: "connection refused",
		},
	}
	spec := WorkloadSpec{
		Command:       []string{"python", "train.py"},
		RequiredRAMMB: 4096,
	}
	plan := Decide(spec, local, []CandidateDevice{smallRemote, downRemote}, Policy{MinSpeedupRatio: 1.15, MinBenefit: 500 * time.Millisecond})
	assert.True(t, plan.IsLocal)
	assert.False(t, plan.Candidates[1].Eligible)
	assert.False(t, plan.Candidates[2].Eligible)
}

func TestDecideRequiresGPU(t *testing.T) {
	local := CandidateDevice{
		Profile: profiler.DeviceProfile{
			Name: "local", IsLocal: true, Available: true,
			CPUCores: 8, RAMAvailableMB: 8192, GPUKnown: true, GPU: nil,
		},
	}
	cpuRemote := CandidateDevice{
		Profile: profiler.DeviceProfile{
			Name: "cpu-node", Available: true, CPUCores: 32, RAMAvailableMB: 32768, GPUKnown: true, GPU: nil,
		},
	}
	gpuRemote := CandidateDevice{
		Profile: profiler.DeviceProfile{
			Name: "gpu-node", Available: true, CPUCores: 16, RAMAvailableMB: 32768,
			GPUKnown: true, GPU: &profiler.GPUProfile{Name: "RTX 4090", MemoryTotalMB: 24576},
		},
	}
	spec := WorkloadSpec{
		Command:     []string{"ffmpeg", "-hwaccel", "cuda", "-i", "a.mp4", "b.mp4"},
		RequiresGPU: true,
	}
	plan := Decide(spec, local, []CandidateDevice{cpuRemote, gpuRemote}, Policy{MinSpeedupRatio: 1.15, MinBenefit: 500 * time.Millisecond})
	assert.False(t, plan.IsLocal)
	assert.Equal(t, "gpu-node", plan.SelectedDevice)
}

func TestDecideForceLocalAndThresholdHysteresis(t *testing.T) {
	local := CandidateDevice{
		Profile:   profiler.DeviceProfile{Name: "local", IsLocal: true, Available: true, CPUCores: 8},
		HistStats: &history.WorkloadStats{Samples: 2, AvgExec: 2 * time.Second},
	}
	slightlyFasterRemote := CandidateDevice{
		Profile:   profiler.DeviceProfile{Name: "node2", Available: true, CPUCores: 10},
		Network:   network.Metrics{Latency: 100 * time.Millisecond, LatencyKnown: true},
		HistStats: &history.WorkloadStats{Samples: 2, AvgExec: 1700 * time.Millisecond},
	}
	plan := Decide(WorkloadSpec{Command: []string{"make"}}, local, []CandidateDevice{slightlyFasterRemote}, Policy{MinSpeedupRatio: 1.15, MinBenefit: 500 * time.Millisecond})
	assert.True(t, plan.IsLocal)

	planForced := Decide(WorkloadSpec{Command: []string{"make"}, ForceLocal: true}, local, []CandidateDevice{slightlyFasterRemote}, Policy{MinSpeedupRatio: 1.0, MinBenefit: 0})
	assert.True(t, planForced.IsLocal)
	assert.Contains(t, planForced.Reason, "--local")
}
