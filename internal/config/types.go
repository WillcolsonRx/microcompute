package config

import (
	"fmt"
	"time"

	"github.com/microcompute/microcompute/internal/util"
)

// CurrentConfigVersion is the schema version for MicroCompute configuration files.
const CurrentConfigVersion = 1

// LocalFallbackMode controls whether and when MicroCompute falls back to local execution.
type LocalFallbackMode string

const (
	// LocalFallbackNever disables automatic fallback to local execution.
	LocalFallbackNever LocalFallbackMode = "never"
	// LocalFallbackPreExec falls back to local only when remote connection, probing,
	// or pre-execution input staging fails before any remote command runs.
	LocalFallbackPreExec LocalFallbackMode = "on-pre-exec-failure"
	// LocalFallbackAlways behaves like on-pre-exec-failure by default and also permits
	// local execution when all remote devices are unavailable or locked.
	LocalFallbackAlways LocalFallbackMode = "always"
)

// Valid reports whether the fallback mode is recognized.
func (m LocalFallbackMode) Valid() bool {
	switch m {
	case LocalFallbackNever, LocalFallbackPreExec, LocalFallbackAlways:
		return true
	}
	return false
}

// Enabled reports whether pre-execution local fallback is allowed.
func (m LocalFallbackMode) Enabled() bool {
	return m == LocalFallbackPreExec || m == LocalFallbackAlways
}

// Device defines a compute device in the user's pool.
type Device struct {
	SSH         []string `yaml:"ssh,omitempty"`
	WorkDir     string   `yaml:"work_dir,omitempty"`
	Local       bool     `yaml:"local,omitempty"`
	Tags        []string `yaml:"tags,omitempty"`
	MaxRAMGB    float64  `yaml:"max_ram_gb,omitempty"`
	CostWeight  float64  `yaml:"cost_weight,omitempty"`
	TailscaleIP string   `yaml:"tailscale_ip,omitempty"`
	Notes       string   `yaml:"notes,omitempty"`
}

// DefaultsConfig holds scheduling, connectivity, and security defaults.
type DefaultsConfig struct {
	ProbeTimeout       time.Duration     `yaml:"probe_timeout"`
	ExecTimeout        time.Duration     `yaml:"exec_timeout"`
	LocalFallback      LocalFallbackMode `yaml:"local_fallback"`
	MinSpeedupRatio    float64           `yaml:"min_speedup_ratio"`
	MinBenefit         time.Duration     `yaml:"min_benefit"`
	AllowSensitive     bool              `yaml:"allow_sensitive_inputs"`
	TailscaleDiscovery bool              `yaml:"tailscale_discovery"`
	RemoteLocking      bool              `yaml:"remote_locking"`
}

// DefaultDefaults returns sensible, conservative production defaults.
func DefaultDefaults() DefaultsConfig {
	return DefaultsConfig{
		ProbeTimeout:       3 * time.Second,
		ExecTimeout:        30 * time.Minute,
		LocalFallback:      LocalFallbackPreExec,
		MinSpeedupRatio:    1.15,
		MinBenefit:         500 * time.Millisecond,
		AllowSensitive:     false,
		TailscaleDiscovery: true,
		RemoteLocking:      false,
	}
}

// GlobalConfig represents ~/.microcompute/config.yaml.
type GlobalConfig struct {
	Version  int               `yaml:"version"`
	Devices  map[string]Device `yaml:"devices"`
	Defaults DefaultsConfig    `yaml:"defaults"`
}

// DefaultGlobalConfig returns a ready-to-save initial global configuration.
func DefaultGlobalConfig() *GlobalConfig {
	return &GlobalConfig{
		Version:  CurrentConfigVersion,
		Devices:  make(map[string]Device),
		Defaults: DefaultDefaults(),
	}
}

// ProjectConfig represents optional per-project .microcompute.yaml settings.
type ProjectConfig struct {
	Version   int                       `yaml:"version"`
	Devices   []string                  `yaml:"devices,omitempty"`
	Workloads map[string]WorkloadPreset `yaml:"workloads,omitempty"`
}

// WorkloadPreset defines reusable workload defaults in .microcompute.yaml.
type WorkloadPreset struct {
	Command     string   `yaml:"command"`
	Inputs      []string `yaml:"inputs,omitempty"`
	Outputs     []string `yaml:"outputs,omitempty"`
	RequiresGPU bool     `yaml:"requires_gpu,omitempty"`
	MinRAMGB    float64  `yaml:"min_ram_gb,omitempty"`
}

// Validate checks GlobalConfig invariants and returns an actionable error on invalid values.
func (c *GlobalConfig) Validate() error {
	if c == nil {
		return fmt.Errorf("global config is nil")
	}
	if c.Version == 0 {
		c.Version = CurrentConfigVersion
	}
	if c.Version != CurrentConfigVersion {
		return fmt.Errorf("unsupported config version %d (expected %d)", c.Version, CurrentConfigVersion)
	}
	if c.Defaults.ProbeTimeout <= 0 {
		return fmt.Errorf("defaults.probe_timeout must be positive, got %s", c.Defaults.ProbeTimeout)
	}
	if c.Defaults.ExecTimeout <= 0 {
		return fmt.Errorf("defaults.exec_timeout must be positive, got %s", c.Defaults.ExecTimeout)
	}
	if !c.Defaults.LocalFallback.Valid() {
		return fmt.Errorf("invalid defaults.local_fallback %q (must be never, on-pre-exec-failure, or always)", c.Defaults.LocalFallback)
	}
	if c.Defaults.MinSpeedupRatio < 1.0 {
		return fmt.Errorf("defaults.min_speedup_ratio must be >= 1.0, got %.2f", c.Defaults.MinSpeedupRatio)
	}
	if c.Defaults.MinBenefit < 0 {
		return fmt.Errorf("defaults.min_benefit must be >= 0, got %s", c.Defaults.MinBenefit)
	}
	for name, dev := range c.Devices {
		if err := util.ValidateDeviceName(name); err != nil {
			return err
		}
		if !dev.Local && len(dev.SSH) == 0 {
			return fmt.Errorf("device %q must specify at least one ssh target or set local: true", name)
		}
		if dev.CostWeight < 0 {
			return fmt.Errorf("device %q cost_weight must be >= 0", name)
		}
		if dev.MaxRAMGB < 0 {
			return fmt.Errorf("device %q max_ram_gb must be >= 0", name)
		}
	}
	return nil
}
