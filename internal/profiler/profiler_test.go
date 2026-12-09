package profiler

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestProfileLocal(t *testing.T) {
	prof := ProfileLocal(context.Background())
	assert.True(t, prof.Available)
	assert.True(t, prof.IsLocal)
	assert.Greater(t, prof.CPUCores, 0)
	assert.Greater(t, prof.RAMTotalMB, int64(0))
	assert.Greater(t, prof.RAMAvailableMB, int64(0))
}

func TestParseRemoteProbeLinux(t *testing.T) {
	raw := `Linux x86_64
---MCSEP---
workstation
---MCSEP---
16
---MCSEP---
1.25 0.90 0.85 2/412 12345
---MCSEP---
MemTotal:       65536000 kB
MemAvailable:   49152000 kB
---MCSEP---
NVIDIA GeForce RTX 4090, 24564, 12`

	prof := ParseRemoteProbeOutput("desktop", raw)
	assert.True(t, prof.Available)
	assert.Equal(t, "linux", prof.OS)
	assert.Equal(t, "amd64", prof.Arch)
	assert.Equal(t, "workstation", prof.Hostname)
	assert.Equal(t, 16, prof.CPUCores)
	require.NotNil(t, prof.LoadAvg1)
	assert.InDelta(t, 1.25, *prof.LoadAvg1, 0.001)
	assert.Equal(t, int64(64000), prof.RAMTotalMB)
	assert.Equal(t, int64(48000), prof.RAMAvailableMB)
	require.NotNil(t, prof.GPU)
	assert.Equal(t, "NVIDIA GeForce RTX 4090", prof.GPU.Name)
	assert.Equal(t, int64(24564), prof.GPU.MemoryTotalMB)

	free, ok := prof.EffectiveFreeCores()
	assert.True(t, ok)
	assert.InDelta(t, 14.75, free, 0.01)
}

func TestParseRemoteProbeDarwin(t *testing.T) {
	raw := `Darwin arm64
---MCSEP---
mac-studio.local
---MCSEP---
12
---MCSEP---
{ 2.50 2.10 1.90 }
---MCSEP---
34359738368
Mach Virtual Memory Statistics: (page size of 16384 bytes)
Pages free:                               102400.
Pages inactive:                           204800.
---MCSEP---
`
	prof := ParseRemoteProbeOutput("studio", raw)
	assert.Equal(t, "darwin", prof.OS)
	assert.Equal(t, "arm64", prof.Arch)
	assert.Equal(t, 12, prof.CPUCores)
	require.NotNil(t, prof.LoadAvg1)
	assert.InDelta(t, 2.50, *prof.LoadAvg1, 0.01)
	assert.Equal(t, int64(32768), prof.RAMTotalMB)
	assert.Greater(t, prof.RAMAvailableMB, int64(4000))
	assert.Nil(t, prof.GPU)
	assert.True(t, prof.GPUKnown)
}
