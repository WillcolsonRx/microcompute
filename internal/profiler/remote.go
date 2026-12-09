package profiler

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/WillcolsonRx/microcompute/pkg/sshutil"
)

const remoteSep = "---MCSEP---"

// RemoteProbeCommand builds a single lightweight POSIX shell command that gathers
// OS/arch, hostname, CPU cores, loadavg, memory info, and optional NVIDIA GPU info.
func RemoteProbeCommand() string {
	return strings.Join([]string{
		"uname -s -m 2>/dev/null || true",
		"echo " + remoteSep,
		"hostname 2>/dev/null || true",
		"echo " + remoteSep,
		"(nproc 2>/dev/null || getconf _NPROCESSORS_ONLN 2>/dev/null || sysctl -n hw.ncpu 2>/dev/null) || true",
		"echo " + remoteSep,
		"(cat /proc/loadavg 2>/dev/null || sysctl -n vm.loadavg 2>/dev/null) || true",
		"echo " + remoteSep,
		"(grep -E '^(MemTotal|MemAvailable|MemFree):' /proc/meminfo 2>/dev/null || (sysctl -n hw.memsize 2>/dev/null; vm_stat 2>/dev/null)) || true",
		"echo " + remoteSep,
		"nvidia-smi --query-gpu=name,memory.total,utilization.gpu --format=csv,noheader,nounits 2>/dev/null || true",
	}, "; ")
}

// ProfileRemote probes a connected remote device over SSH in a single round-trip.
func ProfileRemote(ctx context.Context, name string, client sshutil.SSHClient) DeviceProfile {
	prof := DeviceProfile{
		Name:      name,
		IsLocal:   false,
		Available: false,
		ProbedAt:  time.Now().UTC(),
	}
	if client == nil {
		prof.Error = "no SSH client connected"
		return prof
	}

	var stdout, stderr strings.Builder
	exitCode, err := client.ExecStreamContext(ctx, RemoteProbeCommand(), &stdout, &stderr)
	if err != nil {
		prof.Error = err.Error()
		return prof
	}
	if exitCode != 0 && strings.TrimSpace(stdout.String()) == "" {
		prof.Error = strings.TrimSpace(stderr.String())
		if prof.Error == "" {
			prof.Error = "remote probe exited with non-zero status"
		}
		return prof
	}

	parsed := ParseRemoteProbeOutput(name, stdout.String())
	parsed.ProbedAt = prof.ProbedAt
	return parsed
}

// ParseRemoteProbeOutput parses the output of RemoteProbeCommand into a DeviceProfile.
func ParseRemoteProbeOutput(name, raw string) DeviceProfile {
	prof := DeviceProfile{
		Name:      name,
		IsLocal:   false,
		Available: true,
	}
	sections := strings.Split(raw, remoteSep)
	for i := range sections {
		sections[i] = strings.TrimSpace(sections[i])
	}

	if len(sections) > 0 && sections[0] != "" {
		fields := strings.Fields(sections[0])
		if len(fields) >= 1 {
			prof.OS = strings.ToLower(fields[0])
		}
		if len(fields) >= 2 {
			prof.Arch = normalizeArch(fields[1])
		}
	}
	if len(sections) > 1 && sections[1] != "" {
		prof.Hostname = strings.Fields(sections[1])[0]
	}
	if len(sections) > 2 && sections[2] != "" {
		if cores, err := strconv.Atoi(strings.Fields(sections[2])[0]); err == nil && cores > 0 {
			prof.CPUCores = cores
		}
	}
	if len(sections) > 3 && sections[3] != "" {
		if load1, ok := parseLoadAvg1(sections[3]); ok {
			prof.LoadAvg1 = &load1
		}
	}
	if len(sections) > 4 && sections[4] != "" {
		totalMB, availMB := parseMemInfo(sections[4])
		prof.RAMTotalMB = totalMB
		prof.RAMAvailableMB = availMB
	}
	if len(sections) > 5 {
		prof.GPU = parseNVIDIASMILine(sections[5])
		prof.GPUKnown = true
	}

	return prof
}

func normalizeArch(raw string) string {
	switch strings.ToLower(raw) {
	case "x86_64", "amd64":
		return "amd64"
	case "aarch64", "arm64":
		return "arm64"
	default:
		return strings.ToLower(raw)
	}
}

func parseLoadAvg1(raw string) (float64, bool) {
	cleaned := strings.Trim(raw, "{} \t\r\n")
	fields := strings.Fields(cleaned)
	if len(fields) == 0 {
		return 0, false
	}
	val, err := strconv.ParseFloat(fields[0], 64)
	if err != nil {
		return 0, false
	}
	return val, true
}

func parseMemInfo(raw string) (totalMB, availMB int64) {
	var totalKB, availKB, freeKB int64
	var darwinPageSize int64 = 4096
	var darwinFreePages, darwinInactivePages int64

	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		switch {
		case strings.HasPrefix(line, "MemTotal:"):
			totalKB = parseMeminfoKB(line)
		case strings.HasPrefix(line, "MemAvailable:"):
			availKB = parseMeminfoKB(line)
		case strings.HasPrefix(line, "MemFree:"):
			freeKB = parseMeminfoKB(line)
		case strings.Contains(line, "page size of"):
			for _, f := range strings.Fields(line) {
				if n, err := strconv.ParseInt(f, 10, 64); err == nil && n >= 4096 {
					darwinPageSize = n
				}
			}
		case strings.HasPrefix(line, "Pages free:"):
			darwinFreePages = parseDarwinPages(line)
		case strings.HasPrefix(line, "Pages inactive:"):
			darwinInactivePages = parseDarwinPages(line)
		default:
			if bytesVal, err := strconv.ParseInt(line, 10, 64); err == nil && bytesVal > 1024*1024 {
				totalMB = bytesVal / (1024 * 1024)
			}
		}
	}

	if totalKB > 0 {
		totalMB = totalKB / 1024
		if availKB > 0 {
			availMB = availKB / 1024
		} else if freeKB > 0 {
			availMB = freeKB / 1024
		}
		return totalMB, availMB
	}
	if totalMB > 0 && (darwinFreePages+darwinInactivePages) > 0 {
		availMB = ((darwinFreePages + darwinInactivePages) * darwinPageSize) / (1024 * 1024)
	}
	return totalMB, availMB
}

func parseMeminfoKB(line string) int64 {
	fields := strings.Fields(line)
	if len(fields) < 2 {
		return 0
	}
	v, _ := strconv.ParseInt(fields[1], 10, 64)
	return v
}

func parseDarwinPages(line string) int64 {
	parts := strings.SplitN(line, ":", 2)
	if len(parts) != 2 {
		return 0
	}
	s := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(parts[1]), "."))
	v, _ := strconv.ParseInt(s, 10, 64)
	return v
}
