package cli

import (
	"fmt"
	"time"

	"github.com/WillcolsonRx/microcompute/internal/history"
	"github.com/WillcolsonRx/microcompute/internal/network"
	"github.com/WillcolsonRx/microcompute/internal/profiler"
	"github.com/WillcolsonRx/microcompute/internal/scheduler"
	"github.com/spf13/cobra"
)

type demoResult struct {
	Name            string  `json:"name"`
	SelectedDevice  string  `json:"selected_device"`
	LocalSeconds    float64 `json:"estimated_local_seconds"`
	DesktopSeconds  float64 `json:"estimated_desktop_seconds"`
	TransferSeconds float64 `json:"estimated_transfer_seconds"`
	Reason          string  `json:"reason"`
}

func newDemoCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "demo",
		Short: "Try two simulated placement decisions without SSH",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			const mib = 1024 * 1024
			// Fixed inputs go straight to the real scheduler. Do not load
			// configuration, discover devices, or execute a workload here.
			local := scheduler.CandidateDevice{
				Profile:   profiler.DeviceProfile{Name: "local", IsLocal: true, Available: true, CPUCores: 4},
				HistStats: &history.WorkloadStats{Samples: 1, AvgExec: 12 * time.Second},
			}
			desktop := scheduler.CandidateDevice{
				Profile:   profiler.DeviceProfile{Name: "desktop", Available: true, CPUCores: 16},
				HistStats: &history.WorkloadStats{Samples: 1, AvgExec: 2 * time.Second},
			}
			policy := scheduler.Policy{MinSpeedupRatio: 1.15, MinBenefit: 500 * time.Millisecond}
			scenarios := []struct {
				name          string
				input, output int64
				latency       time.Duration
				bandwidth     float64
			}{
				{"Small files on a fast LAN", 8 * mib, 2 * mib, 2 * time.Millisecond, 100 * mib},
				{"Large files on a slow link", 50 * mib, 50 * mib, 45 * time.Millisecond, 2 * mib},
			}

			results := make([]demoResult, 0, len(scenarios))
			for _, s := range scenarios {
				desktop.Network = network.Metrics{
					Latency: s.latency, LatencyKnown: true, BandwidthKnown: true,
					UploadBytesPerSec: s.bandwidth, DownloadBytesPerSec: s.bandwidth,
				}
				plan := scheduler.Decide(scheduler.WorkloadSpec{
					InputBytes: s.input, EstimatedOutputBytes: s.output,
				}, local, []scheduler.CandidateDevice{desktop}, policy)
				remote := plan.Candidates[1]
				reason := "The desktop saves more compute time than it spends on connection and file transfers."
				if plan.IsLocal {
					reason = "Connection and file transfers cost more time than the desktop saves in compute."
				}
				results = append(results, demoResult{
					Name: s.name, SelectedDevice: plan.SelectedDevice, Reason: reason,
					LocalSeconds:    plan.LocalEstimate.TotalEstimatedTime.Seconds(),
					DesktopSeconds:  remote.TotalEstimatedTime.Seconds(),
					TransferSeconds: (remote.InputTransferTime + remote.OutputTransferTime).Seconds(),
				})
			}

			out := cmd.OutOrStdout()
			if flagJSON {
				return writeJSON(out, struct {
					Simulated bool         `json:"simulated"`
					Scenarios []demoResult `json:"scenarios"`
				}{Simulated: true, Scenarios: results})
			}
			fmt.Fprintln(out, "MicroCompute demo: simulated inputs, not benchmarks. No jobs are run.")
			for _, result := range results {
				fmt.Fprintf(out, "\n%s → %s\n  Estimated: local %.2fs; desktop %.2fs (%.2fs file transfer)\n  %s\n",
					result.Name, result.SelectedDevice, result.LocalSeconds, result.DesktopSeconds, result.TransferSeconds, result.Reason)
			}
			return nil
		},
	}
}
