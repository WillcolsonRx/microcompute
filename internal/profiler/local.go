package profiler

import (
	"context"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/load"
	"github.com/shirou/gopsutil/v4/mem"
)

// ProfileLocal measures the current machine's CPU, RAM, OS, and optional GPU capabilities.
// Sub-probes execute concurrently to minimize scheduling latency.
func ProfileLocal(ctx context.Context) DeviceProfile {
	prof := DeviceProfile{
		Name:      "local",
		IsLocal:   true,
		Available: true,
		OS:        runtime.GOOS,
		Arch:      runtime.GOARCH,
		CPUCores:  runtime.NumCPU(),
		ProbedAt:  time.Now().UTC(),
	}

	if hn, err := os.Hostname(); err == nil {
		prof.Hostname = hn
	}

	var mu sync.Mutex
	var wg sync.WaitGroup

	wg.Add(1)
	go func() {
		defer wg.Done()
		if counts, err := cpu.CountsWithContext(ctx, true); err == nil && counts > 0 {
			mu.Lock()
			prof.CPUCores = counts
			mu.Unlock()
		}
		if pcts, err := cpu.PercentWithContext(ctx, 80*time.Millisecond, false); err == nil && len(pcts) > 0 {
			val := pcts[0]
			mu.Lock()
			prof.CPUUsagePct = &val
			mu.Unlock()
		}
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		if avg, err := load.AvgWithContext(ctx); err == nil && avg != nil {
			if runtime.GOOS != "windows" || avg.Load1 > 0 {
				val := avg.Load1
				mu.Lock()
				prof.LoadAvg1 = &val
				mu.Unlock()
			}
		}
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		if vm, err := mem.VirtualMemoryWithContext(ctx); err == nil && vm != nil {
			mu.Lock()
			prof.RAMTotalMB = int64(vm.Total / (1024 * 1024))
			prof.RAMAvailableMB = int64(vm.Available / (1024 * 1024))
			mu.Unlock()
		}
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		gpu, known := probeLocalNVIDIA(ctx)
		mu.Lock()
		prof.GPU = gpu
		prof.GPUKnown = known
		mu.Unlock()
	}()

	wg.Wait()
	return prof
}

func probeLocalNVIDIA(ctx context.Context) (*GPUProfile, bool) {
	if _, err := exec.LookPath("nvidia-smi"); err != nil {
		return nil, true
	}
	probeCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(probeCtx, "nvidia-smi",
		"--query-gpu=name,memory.total,utilization.gpu",
		"--format=csv,noheader,nounits").Output()
	if err != nil {
		return nil, false
	}
	return parseNVIDIASMILine(string(out)), true
}

func parseNVIDIASMILine(raw string) *GPUProfile {
	for _, line := range strings.Split(strings.TrimSpace(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.Split(line, ",")
		if len(parts) < 1 {
			continue
		}
		gpu := &GPUProfile{Name: strings.TrimSpace(parts[0])}
		if len(parts) >= 2 {
			if memMB, err := strconv.ParseInt(strings.TrimSpace(parts[1]), 10, 64); err == nil {
				gpu.MemoryTotalMB = memMB
			}
		}
		if len(parts) >= 3 {
			if utilPct, err := strconv.ParseFloat(strings.TrimSpace(parts[2]), 64); err == nil {
				gpu.Utilization = utilPct
			}
		}
		return gpu
	}
	return nil
}
