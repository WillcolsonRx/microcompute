package doctor

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/WillcolsonRx/microcompute/internal/config"
	"github.com/WillcolsonRx/microcompute/internal/orchestrator"
	"github.com/WillcolsonRx/microcompute/internal/profiler"
	"github.com/pkg/sftp"
)

// Status represents a diagnostic check outcome.
type Status string

const (
	StatusPass Status = "pass"
	StatusWarn Status = "warn"
	StatusFail Status = "fail"
)

// CheckResult is one structured diagnostic line item.
type CheckResult struct {
	Category   string `json:"category"`
	Name       string `json:"name"`
	Status     Status `json:"status"`
	Message    string `json:"message"`
	Suggestion string `json:"suggestion,omitempty"`
}

// RunDiagnostics inspects configuration, SSH files, local hardware, optional tools, and registered devices.
func RunDiagnostics(ctx context.Context, cfgPath string, eng *orchestrator.Engine) []CheckResult {
	var results []CheckResult

	// 1. Config file check
	cfg, exists, err := config.LoadGlobal(cfgPath)
	if err != nil {
		results = append(results, CheckResult{
			Category:   "CONFIG",
			Name:       "global-config",
			Status:     StatusFail,
			Message:    err.Error(),
			Suggestion: "Fix syntax/values or run 'microcompute init --force'.",
		})
		return results
	}
	if !exists {
		results = append(results, CheckResult{
			Category:   "CONFIG",
			Name:       "global-config",
			Status:     StatusWarn,
			Message:    "No global config found; using defaults",
			Suggestion: "Run 'microcompute init' to initialize your configuration.",
		})
	} else {
		results = append(results, CheckResult{
			Category: "CONFIG",
			Name:     "global-config",
			Status:   StatusPass,
			Message:  fmt.Sprintf("Loaded valid config (%d device(s) registered)", len(cfg.Devices)),
		})
	}

	// 2. Local profiler check
	localProf := profiler.ProfileLocal(ctx)
	results = append(results, CheckResult{
		Category: "LOCAL",
		Name:     "hardware-profiler",
		Status:   StatusPass,
		Message:  fmt.Sprintf("%s/%s: %d cores, %d MB RAM available (%d MB total)", localProf.OS, localProf.Arch, localProf.CPUCores, localProf.RAMAvailableMB, localProf.RAMTotalMB),
	})

	// 3. SSH known_hosts check
	if home, err := os.UserHomeDir(); err == nil {
		kh := filepath.Join(home, ".ssh", "known_hosts")
		if _, err := os.Stat(kh); err == nil {
			results = append(results, CheckResult{
				Category: "SECURITY",
				Name:     "ssh-known-hosts",
				Status:   StatusPass,
				Message:  fmt.Sprintf("Host-key verification enabled (%s)", kh),
			})
		} else {
			results = append(results, CheckResult{
				Category:   "SECURITY",
				Name:       "ssh-known-hosts",
				Status:     StatusWarn,
				Message:    fmt.Sprintf("No %s found yet; strict host-key checking will reject unknown hosts", kh),
				Suggestion: "Connect once with 'ssh user@host' or 'ssh-keyscan' to record trusted host keys.",
			})
		}
	}

	// 4. Optional Tailscale check
	if _, err := exec.LookPath("tailscale"); err == nil {
		results = append(results, CheckResult{
			Category: "NETWORK",
			Name:     "tailscale-cli",
			Status:   StatusPass,
			Message:  "Optional Tailscale CLI detected",
		})
	} else {
		results = append(results, CheckResult{
			Category: "NETWORK",
			Name:     "tailscale-cli",
			Status:   StatusPass,
			Message:  "Tailscale not installed (optional; standard SSH active)",
		})
	}

	// 5. Device connectivity, SFTP, and capability probes
	if eng != nil && len(cfg.Devices) > 0 {
		_, probed := eng.ProbeAll(ctx, "")
		defer orchestrator.CloseProbed(probed)
		for _, pd := range probed {
			if !pd.Profile.Available {
				results = append(results, CheckResult{
					Category:   "DEVICES",
					Name:       pd.Name,
					Status:     StatusFail,
					Message:    fmt.Sprintf("Unreachable: %s", pd.Profile.Error),
					Suggestion: "Verify host is online, SSH key auth works, and host key is in ~/.ssh/known_hosts.",
				})
				continue
			}
			sftpMsg := "SFTP ok"
			st := StatusPass
			if pd.RawSSH != nil {
				sc, sErr := sftp.NewClient(pd.RawSSH)
				if sErr != nil {
					st = StatusFail
					sftpMsg = "SFTP failed: " + sErr.Error()
				} else {
					_ = sc.Close()
				}
			}
			results = append(results, CheckResult{
				Category: "DEVICES",
				Name:     pd.Name,
				Status:   st,
				Message: fmt.Sprintf("%s/%s, %d cores, %d MB free RAM, RTT %s (%s)",
					pd.Profile.OS, pd.Profile.Arch, pd.Profile.CPUCores, pd.Profile.RAMAvailableMB,
					pd.Network.Latency.Round(time.Millisecond), sftpMsg),
			})
		}
	}

	return results
}
