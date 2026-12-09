package profiler

import (
	"math"
	"time"
)

// GPUProfile describes a discovered hardware accelerator.
type GPUProfile struct {
	Name          string  `json:"name"`
	MemoryTotalMB int64   `json:"memory_total_mb,omitempty"`
	Utilization   float64 `json:"utilization_pct,omitempty"`
}

// DeviceProfile captures hardware capacity and current load for a local or remote device.
// Pointer fields distinguish unknown measurements (nil) from zero.
type DeviceProfile struct {
	Name           string      `json:"name"`
	IsLocal        bool        `json:"is_local"`
	Available      bool        `json:"available"`
	OS             string      `json:"os,omitempty"`
	Arch           string      `json:"arch,omitempty"`
	Hostname       string      `json:"hostname,omitempty"`
	CPUCores       int         `json:"cpu_cores,omitempty"`
	CPUUsagePct    *float64    `json:"cpu_usage_pct,omitempty"`
	LoadAvg1       *float64    `json:"load_avg_1,omitempty"`
	RAMTotalMB     int64       `json:"ram_total_mb,omitempty"`
	RAMAvailableMB int64       `json:"ram_available_mb,omitempty"`
	GPUKnown       bool        `json:"gpu_known"`
	GPU            *GPUProfile `json:"gpu,omitempty"`
	Busy           bool        `json:"busy"`
	Error          string      `json:"error,omitempty"`
	ProbedAt       time.Time   `json:"probed_at"`
}

// EffectiveFreeCores estimates currently available compute cores from CPU count and load/usage.
// Returns (0, false) if CPUCores is unknown.
func (p DeviceProfile) EffectiveFreeCores() (float64, bool) {
	if p.CPUCores <= 0 {
		return 0, false
	}
	cores := float64(p.CPUCores)
	if p.CPUUsagePct != nil {
		used := math.Max(0, math.Min(98, *p.CPUUsagePct))
		return math.Max(0.2, cores*(1.0-used/100.0)), true
	}
	if p.LoadAvg1 != nil {
		return math.Max(0.2, cores-*p.LoadAvg1), true
	}
	return cores, true
}
