package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/WillcolsonRx/microcompute/internal/config"
	"github.com/WillcolsonRx/microcompute/internal/doctor"
	mcerrors "github.com/WillcolsonRx/microcompute/internal/errors"
	"github.com/WillcolsonRx/microcompute/internal/history"
	"github.com/WillcolsonRx/microcompute/internal/network"
	"github.com/WillcolsonRx/microcompute/internal/orchestrator"
	"github.com/WillcolsonRx/microcompute/internal/scheduler"
	"github.com/WillcolsonRx/microcompute/internal/util"
	"github.com/WillcolsonRx/microcompute/pkg/sshutil"
	"github.com/spf13/cobra"
)

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func openEngine() (*config.GlobalConfig, *history.Store, *orchestrator.Engine, error) {
	cfg, _, err := config.LoadGlobal(flagConfig)
	if err != nil {
		return nil, nil, nil, mcerrors.WrapWithCode(err, mcerrors.ErrConfig, "Failed to load configuration", "Check your config file or run 'microcompute init'.")
	}
	store, err := history.Open("")
	if err != nil {
		return nil, nil, nil, mcerrors.WrapWithCode(err, mcerrors.ErrConfig, "Failed to open stats store", "Check permissions on ~/.microcompute.")
	}
	return cfg, store, orchestrator.NewEngine(cfg, store, nil), nil
}

type discoveredCandidate struct {
	Name   string `json:"name"`
	Target string `json:"target"`
	Source string `json:"source"`
}

func discoverCandidates(ctx interface {
	Deadline() (time.Time, bool)
	Done() <-chan struct{}
	Err() error
	Value(key any) any
}) []discoveredCandidate {
	var found []discoveredCandidate
	seen := make(map[string]bool)

	if sshEntries, err := sshutil.ParseSSHConfig(); err == nil {
		for _, e := range sshEntries {
			if e.Alias == "" || util.ValidateDeviceName(e.Alias) != nil || seen[e.Alias] {
				continue
			}
			seen[e.Alias] = true
			found = append(found, discoveredCandidate{
				Name:   e.Alias,
				Target: e.Alias,
				Source: "ssh_config",
			})
		}
	}
	if peers, err := network.DiscoverTailscalePeers(ctx); err == nil {
		for _, p := range peers {
			if !p.Online || p.HostName == "" || len(p.TailscaleIPs) == 0 {
				continue
			}
			name := sanitizeDeviceCandidate(p.HostName)
			if name == "" || seen[name] {
				continue
			}
			seen[name] = true
			found = append(found, discoveredCandidate{
				Name:   name,
				Target: p.TailscaleIPs[0],
				Source: "tailscale",
			})
		}
	}
	return found
}

func sanitizeDeviceCandidate(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '.' || r == '_' || r == '-' {
			b.WriteRune(r)
		} else if r == ' ' {
			b.WriteRune('-')
		}
	}
	cand := b.String()
	if util.ValidateDeviceName(cand) != nil {
		return ""
	}
	return cand
}

func newInitCmd() *cobra.Command {
	var (
		force      bool
		noDiscover bool
		autoAdd    bool
	)
	cmd := &cobra.Command{
		Use:   "init",
		Short: "Initialize MicroCompute configuration",
		RunE: func(cmd *cobra.Command, args []string) error {
			path := flagConfig
			if path == "" {
				var err error
				path, err = config.GlobalConfigPath()
				if err != nil {
					return err
				}
			}
			_, exists, err := config.LoadGlobal(path)
			if err == nil && exists && !force {
				if flagJSON {
					return writeJSON(cmd.OutOrStdout(), map[string]any{"status": "exists", "path": path})
				}
				fmt.Fprintf(cmd.OutOrStdout(), "Configuration already exists at %s (pass --force to overwrite)\n", path)
				return nil
			}
			cfg := config.DefaultGlobalConfig()
			var discovered []discoveredCandidate
			if !noDiscover {
				discovered = discoverCandidates(cmd.Context())
				if autoAdd {
					for _, d := range discovered {
						cfg.Devices[d.Name] = config.Device{
							SSH:     []string{d.Target},
							WorkDir: "/tmp/microcompute-jobs",
						}
					}
				}
			}
			if err := config.SaveGlobal(path, cfg); err != nil {
				return err
			}
			if flagJSON {
				return writeJSON(cmd.OutOrStdout(), map[string]any{
					"status":     "initialized",
					"path":       path,
					"discovered": discovered,
					"auto_added": autoAdd,
				})
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Initialized MicroCompute config at %s\n", path)
			if len(discovered) > 0 && !autoAdd {
				fmt.Fprintln(cmd.OutOrStdout(), "\nDiscovered SSH/Tailscale candidate devices:")
				for _, d := range discovered {
					fmt.Fprintf(cmd.OutOrStdout(), "  [%s] microcompute device add %s %s\n", d.Source, d.Name, d.Target)
				}
			} else if len(discovered) > 0 && autoAdd {
				fmt.Fprintf(cmd.OutOrStdout(), "Auto-registered %d discovered device(s); verify with 'microcompute doctor'.\n", len(discovered))
			} else {
				fmt.Fprintln(cmd.OutOrStdout(), "Next: microcompute device add desktop user@desktop")
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&force, "force", false, "Overwrite existing configuration file")
	cmd.Flags().BoolVar(&noDiscover, "no-discover", false, "Skip scanning ~/.ssh/config and Tailscale peers")
	cmd.Flags().BoolVar(&autoAdd, "auto-add", false, "Automatically register discovered SSH/Tailscale devices")
	return cmd
}

func newDeviceCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "device",
		Short: "Manage registered compute devices",
	}
	cmd.AddCommand(newDeviceAddCmd(), newDeviceRemoveCmd())
	return cmd
}

func newDeviceAddCmd() *cobra.Command {
	var (
		sshAliases []string
		workDir    string
		tags       []string
		localDev   bool
		maxRAMGB   float64
		costWeight float64
		skipProbe  bool
	)
	cmd := &cobra.Command{
		Use:   "add <name> [user@host]",
		Short: "Register a remote or local compute device",
		Args:  cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := args[0]
			if err := util.ValidateDeviceName(name); err != nil {
				return mcerrors.WrapWithCode(err, mcerrors.ErrValidation, "Invalid device name", "Use alphanumeric characters, '.', '_', or '-' (not 'local' or 'all').")
			}
			aliases := append([]string{}, sshAliases...)
			if len(args) == 2 {
				aliases = append([]string{args[1]}, aliases...)
			}
			if !localDev && len(aliases) == 0 {
				return mcerrors.New(mcerrors.ErrValidation, "Missing SSH target", "Pass user@host or --ssh alias (or --local for local device entry).")
			}

			cfg, _, err := config.LoadGlobal(flagConfig)
			if err != nil {
				return err
			}
			dev := config.Device{
				SSH:        aliases,
				WorkDir:    workDir,
				Local:      localDev,
				Tags:       tags,
				MaxRAMGB:   maxRAMGB,
				CostWeight: costWeight,
			}
			cfg.Devices[name] = dev
			if err := config.SaveGlobal(flagConfig, cfg); err != nil {
				return err
			}

			var probeInfo map[string]any
			if !skipProbe && !localDev {
				_, _, eng, err := openEngine()
				if err == nil {
					_, probed := eng.ProbeAll(cmd.Context(), name)
					defer orchestrator.CloseProbed(probed)
					if len(probed) > 0 {
						p := probed[0]
						probeInfo = map[string]any{
							"available": p.Profile.Available,
							"os":        p.Profile.OS,
							"arch":      p.Profile.Arch,
							"cpu_cores": p.Profile.CPUCores,
							"ram_mb":    p.Profile.RAMTotalMB,
							"latency":   p.Network.Latency.String(),
							"error":     p.Profile.Error,
						}
					}
				}
			}

			if flagJSON {
				return writeJSON(cmd.OutOrStdout(), map[string]any{
					"status": "added",
					"name":   name,
					"device": dev,
					"probe":  probeInfo,
				})
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Registered device %q (%s)\n", name, strings.Join(aliases, ", "))
			if probeInfo != nil {
				if avail, _ := probeInfo["available"].(bool); avail {
					fmt.Fprintf(cmd.OutOrStdout(), "  Probe OK: %s/%s, %d cores, %d MB RAM, RTT %s\n",
						probeInfo["os"], probeInfo["arch"], probeInfo["cpu_cores"], probeInfo["ram_mb"], probeInfo["latency"])
				} else {
					fmt.Fprintf(cmd.OutOrStdout(), "  Probe warning: %v (saved anyway; run 'microcompute doctor' to troubleshoot)\n", probeInfo["error"])
				}
			}
			return nil
		},
	}
	cmd.Flags().StringSliceVar(&sshAliases, "ssh", nil, "Additional SSH aliases/hostnames in priority order")
	cmd.Flags().StringVar(&workDir, "work-dir", "/tmp/microcompute-jobs", "Base remote working directory for isolated job sandboxes")
	cmd.Flags().StringSliceVar(&tags, "tags", nil, "Optional capability tags (e.g. gpu,arm64)")
	cmd.Flags().BoolVar(&localDev, "local", false, "Register as a local execution profile")
	cmd.Flags().Float64Var(&maxRAMGB, "max-ram-gb", 0, "Optional RAM cap (GB) advertised to the scheduler")
	cmd.Flags().Float64Var(&costWeight, "cost-weight", 1.0, "Preference multiplier (<1 prefers device, >1 penalizes)")
	cmd.Flags().BoolVar(&skipProbe, "skip-probe", false, "Skip initial SSH connectivity and hardware probe")
	return cmd
}

func newDeviceRemoveCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "remove <name>",
		Short: "Remove a registered device",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := args[0]
			cfg, _, err := config.LoadGlobal(flagConfig)
			if err != nil {
				return err
			}
			if _, ok := cfg.Devices[name]; !ok {
				return mcerrors.New(mcerrors.ErrHostNotFound, fmt.Sprintf("Device %q is not registered", name), "List devices with 'microcompute devices'.")
			}
			delete(cfg.Devices, name)
			if err := config.SaveGlobal(flagConfig, cfg); err != nil {
				return err
			}
			if flagJSON {
				return writeJSON(cmd.OutOrStdout(), map[string]string{"status": "removed", "name": name})
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Removed device %q\n", name)
			return nil
		},
	}
}

func newDevicesCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "devices",
		Short: "List local and registered devices with live hardware & connectivity status",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, _, eng, err := openEngine()
			if err != nil {
				return err
			}
			localProf, probed := eng.ProbeAll(cmd.Context(), "")
			defer orchestrator.CloseProbed(probed)

			var tsPeers []network.TailscalePeer
			if cfg.Defaults.TailscaleDiscovery {
				tsPeers, _ = network.DiscoverTailscalePeers(cmd.Context())
			}

			if flagJSON {
				return writeJSON(cmd.OutOrStdout(), map[string]any{
					"local":           localProf,
					"devices":         probed,
					"tailscale_peers": tsPeers,
				})
			}

			tw := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 4, 2, ' ', 0)
			fmt.Fprintln(tw, "DEVICE\tSTATUS\tOS/ARCH\tCORES\tFREE RAM\tGPU\tRTT\tDETAILS")
			gpuStr := "none"
			if localProf.GPU != nil {
				gpuStr = localProf.GPU.Name
			}
			fmt.Fprintf(tw, "%s\t%s\t%s/%s\t%d\t%d MB\t%s\t%s\t%s\n",
				"local", "ready", localProf.OS, localProf.Arch, localProf.CPUCores, localProf.RAMAvailableMB, gpuStr, "0ms", localProf.Hostname)

			for _, d := range probed {
				status := "unreachable"
				rtt := "-"
				details := d.Profile.Error
				if d.Profile.Available {
					status = "ready"
					rtt = d.Network.Latency.Round(time.Millisecond).String()
					details = d.Network.ConnectedVia
					if d.Network.Transport != "" {
						details = fmt.Sprintf("%s (%s)", details, d.Network.Transport)
					}
				}
				dGPU := "none"
				if !d.Profile.GPUKnown {
					dGPU = "unknown"
				} else if d.Profile.GPU != nil {
					dGPU = d.Profile.GPU.Name
				}
				fmt.Fprintf(tw, "%s\t%s\t%s/%s\t%d\t%d MB\t%s\t%s\t%s\n",
					d.Name, status, d.Profile.OS, d.Profile.Arch, d.Profile.CPUCores, d.Profile.RAMAvailableMB, dGPU, rtt, details)
			}
			_ = tw.Flush()

			if len(tsPeers) > 0 {
				online := 0
				for _, p := range tsPeers {
					if p.Online {
						online++
					}
				}
				fmt.Fprintf(cmd.OutOrStdout(), "\nTailscale peers discovered: %d online / %d total\n", online, len(tsPeers))
			}
			return nil
		},
	}
}

func newDoctorCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "doctor",
		Short: "Diagnose configuration, SSH trust, local profiler, and remote device health",
		RunE: func(cmd *cobra.Command, args []string) error {
			_, _, eng, err := openEngine()
			if err != nil {
				// Still run diagnostics on config failure
				eng = nil
			}
			results := doctor.RunDiagnostics(cmd.Context(), flagConfig, eng)
			if flagJSON {
				return writeJSON(cmd.OutOrStdout(), results)
			}
			failures := 0
			for _, r := range results {
				badge := "[PASS]"
				switch r.Status {
				case doctor.StatusWarn:
					badge = "[WARN]"
				case doctor.StatusFail:
					badge = "[FAIL]"
					failures++
				}
				fmt.Fprintf(cmd.OutOrStdout(), "%s %-8s %-18s %s\n", badge, r.Category, r.Name, r.Message)
				if r.Suggestion != "" {
					fmt.Fprintf(cmd.OutOrStdout(), "       -> %s\n", r.Suggestion)
				}
			}
			if failures > 0 {
				return mcerrors.NewExitError(1)
			}
			return nil
		},
	}
}

func newBenchmarkCmd() *cobra.Command {
	var (
		deviceFilter string
		sizeKB       int
	)
	cmd := &cobra.Command{
		Use:   "benchmark",
		Short: "Measure local & remote CPU speed, SSH latency, and SFTP throughput",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, store, eng, err := openEngine()
			if err != nil {
				return err
			}
			localBench := orchestrator.BenchmarkLocal()
			if err := store.SaveBenchmark(localBench); err != nil {
				return err
			}

			results := []history.DeviceBenchmark{localBench}
			names := make([]string, 0, len(cfg.Devices))
			for name := range cfg.Devices {
				if deviceFilter != "" && name != deviceFilter {
					continue
				}
				names = append(names, name)
			}
			sort.Strings(names)

			errs := make(map[string]string)
			for _, name := range names {
				b, bErr := eng.BenchmarkRemote(cmd.Context(), name, sizeKB*1024)
				if bErr != nil {
					errs[name] = bErr.Error()
					continue
				}
				if err := store.SaveBenchmark(b); err != nil {
					return err
				}
				results = append(results, b)
			}

			if flagJSON {
				return writeJSON(cmd.OutOrStdout(), map[string]any{
					"benchmarks": results,
					"errors":     errs,
				})
			}

			tw := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 4, 2, ' ', 0)
			fmt.Fprintln(tw, "DEVICE\tCPU OPS/S\tLATENCY\tUPLOAD (MB/s)\tDOWNLOAD (MB/s)")
			for _, b := range results {
				up := "-"
				down := "-"
				lat := "-"
				if b.UploadBytesPerSec > 0 {
					up = fmt.Sprintf("%.2f", b.UploadBytesPerSec/(1024*1024))
				}
				if b.DownloadBytesPerSec > 0 {
					down = fmt.Sprintf("%.2f", b.DownloadBytesPerSec/(1024*1024))
				}
				if b.Latency > 0 {
					lat = b.Latency.Round(time.Millisecond).String()
				}
				cpuStr := "unknown"
				if b.CPUScoreOpsPerSec > 0 {
					cpuStr = fmt.Sprintf("%.0f", b.CPUScoreOpsPerSec)
				}
				fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", b.Device, cpuStr, lat, up, down)
			}
			_ = tw.Flush()
			for name, msg := range errs {
				fmt.Fprintf(cmd.ErrOrStderr(), "Warning: benchmark failed for %q: %s\n", name, msg)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&deviceFilter, "device", "", "Benchmark only the named remote device")
	cmd.Flags().IntVar(&sizeKB, "size-kb", 512, "SFTP throughput test payload size in KiB")
	return cmd
}

// applyProjectPreset expands a named workload preset from .microcompute.yaml when args[0] matches,
// and applies project-level device allowlists if configured.
func applyProjectPreset(req orchestrator.RunRequest) (orchestrator.RunRequest, error) {
	proj, found, err := config.LoadProject(req.WorkDir)
	if err != nil {
		return req, err
	}
	if !found || proj == nil {
		return req, nil
	}
	if len(req.AllowedDevices) == 0 && len(proj.Devices) > 0 {
		req.AllowedDevices = append([]string(nil), proj.Devices...)
	}
	if len(req.Command) == 1 && len(proj.Workloads) > 0 {
		if preset, ok := proj.Workloads[req.Command[0]]; ok {
			argv, err := splitCommandWords(preset.Command)
			if err != nil {
				return req, fmt.Errorf("invalid command in preset %q: %w", req.Command[0], err)
			}
			if len(argv) == 0 {
				return req, fmt.Errorf("preset %q has an empty command", req.Command[0])
			}
			req.Command = argv
			if len(req.Inputs) == 0 && len(preset.Inputs) > 0 {
				req.Inputs = append([]string(nil), preset.Inputs...)
			}
			if len(req.Outputs) == 0 && len(preset.Outputs) > 0 {
				req.Outputs = append([]string(nil), preset.Outputs...)
			}
			if !req.RequiresGPU && preset.RequiresGPU {
				req.RequiresGPU = true
			}
			if req.RequiredRAMMB == 0 && preset.MinRAMGB > 0 {
				req.RequiredRAMMB = int64(preset.MinRAMGB * 1024)
			}
		}
	}
	return req, nil
}

// splitCommandWords splits a preset command string respecting single and double quotes.
func splitCommandWords(raw string) ([]string, error) {
	var args []string
	var cur strings.Builder
	inSingle := false
	inDouble := false
	hasToken := false

	for i := 0; i < len(raw); i++ {
		c := raw[i]
		switch {
		case inSingle:
			if c == '\'' {
				inSingle = false
			} else {
				cur.WriteByte(c)
			}
		case inDouble:
			if c == '"' {
				inDouble = false
			} else if c == '\\' && i+1 < len(raw) {
				i++
				cur.WriteByte(raw[i])
			} else {
				cur.WriteByte(c)
			}
		default:
			switch c {
			case ' ', '\t', '\n', '\r':
				if hasToken {
					args = append(args, cur.String())
					cur.Reset()
					hasToken = false
				}
			case '\'':
				inSingle = true
				hasToken = true
			case '"':
				inDouble = true
				hasToken = true
			default:
				cur.WriteByte(c)
				hasToken = true
			}
		}
	}
	if inSingle || inDouble {
		return nil, fmt.Errorf("unterminated quote in command %q", raw)
	}
	if hasToken {
		args = append(args, cur.String())
	}
	return args, nil
}

func newPlanCmd() *cobra.Command {
	var (
		inputs         []string
		outputs        []string
		device         string
		forceLocal     bool
		ramMB          int64
		requiresGPU    bool
		allowSensitive bool
		explain        bool
	)
	cmd := &cobra.Command{
		Use:   "plan [flags] -- <command> [args...]",
		Short: "Explain where MicroCompute would run a workload without executing it",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			_, _, eng, err := openEngine()
			if err != nil {
				return err
			}
			req, err := applyProjectPreset(orchestrator.RunRequest{
				Command:        args,
				Inputs:         inputs,
				Outputs:        outputs,
				RequiredRAMMB:  ramMB,
				RequiresGPU:    requiresGPU,
				ForceLocal:     forceLocal,
				PreferredDev:   device,
				AllowSensitive: allowSensitive,
				Explain:        explain,
			})
			if err != nil {
				return mcerrors.WrapWithCode(err, mcerrors.ErrConfig, "Failed to apply .microcompute.yaml preset", "Check syntax in .microcompute.yaml.")
			}
			plan, _, _, probed, err := eng.BuildPlan(cmd.Context(), req)
			defer orchestrator.CloseProbed(probed)
			if err != nil {
				return err
			}
			if flagJSON {
				return writeJSON(cmd.OutOrStdout(), plan)
			}
			printPlan(cmd.OutOrStdout(), plan)
			return nil
		},
	}
	cmd.Flags().StringArrayVar(&inputs, "input", nil, "Declared input file or directory to stage remotely")
	cmd.Flags().StringArrayVar(&outputs, "output", nil, "Declared output file or directory to retrieve")
	cmd.Flags().StringVar(&device, "device", "", "Prefer or pin a specific registered device")
	cmd.Flags().BoolVar(&forceLocal, "local", false, "Force local execution")
	cmd.Flags().Int64Var(&ramMB, "ram-mb", 0, "Minimum free RAM (MB) required by workload")
	cmd.Flags().BoolVar(&requiresGPU, "gpu", false, "Workload requires a GPU")
	cmd.Flags().BoolVar(&allowSensitive, "allow-sensitive", false, "Explicitly permit staging sensitive paths (.env, keys, etc.)")
	cmd.Flags().BoolVar(&explain, "explain", true, "Print detailed placement cost breakdown")
	return cmd
}

func newRunCmd() *cobra.Command {
	var (
		inputs         []string
		outputs        []string
		device         string
		forceLocal     bool
		ramMB          int64
		requiresGPU    bool
		allowSensitive bool
		noFallback     bool
		keepRemote     bool
		explain        bool
		timeout        time.Duration
	)
	cmd := &cobra.Command{
		Use:   "run [flags] -- <command> [args...]",
		Short: "Evaluate placement, stage declared inputs, execute workload, and retrieve outputs",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			_, _, eng, err := openEngine()
			if err != nil {
				return err
			}
			req, err := applyProjectPreset(orchestrator.RunRequest{
				Command:        args,
				Inputs:         inputs,
				Outputs:        outputs,
				RequiredRAMMB:  ramMB,
				RequiresGPU:    requiresGPU,
				ForceLocal:     forceLocal,
				PreferredDev:   device,
				AllowSensitive: allowSensitive,
				NoFallback:     noFallback,
				KeepRemoteDir:  keepRemote,
				Explain:        explain,
				Timeout:        timeout,
			})
			if err != nil {
				return mcerrors.WrapWithCode(err, mcerrors.ErrConfig, "Failed to apply .microcompute.yaml preset", "Check syntax in .microcompute.yaml.")
			}

			outWriter := cmd.OutOrStdout()
			errWriter := cmd.ErrOrStderr()
			if flagJSON {
				// Keep stdout clean for structured JSON summary by routing child output to stderr.
				outWriter = cmd.ErrOrStderr()
			}
			outcome, runErr := eng.Run(cmd.Context(), req, outWriter, errWriter)

			if flagJSON {
				_ = writeJSON(cmd.OutOrStdout(), outcome)
			} else if explain && outcome.Plan.SelectedDevice != "" {
				fmt.Fprintf(cmd.ErrOrStderr(), "\n[microcompute] executed_on=%s exit=%d exec=%s transfer=%s total=%s\n",
					outcome.ExecutedOn, outcome.ExitCode,
					outcome.ExecDuration.Round(time.Millisecond),
					outcome.TransferDuration.Round(time.Millisecond),
					outcome.TotalDuration.Round(time.Millisecond))
				fmt.Fprintf(cmd.ErrOrStderr(), "[microcompute] reason: %s\n", outcome.Plan.Reason)
			}

			if runErr != nil {
				return runErr
			}
			if outcome.ExitCode != 0 {
				return mcerrors.NewExitError(outcome.ExitCode)
			}
			return nil
		},
	}
	cmd.Flags().StringArrayVar(&inputs, "input", nil, "Declared input file or directory to stage remotely")
	cmd.Flags().StringArrayVar(&outputs, "output", nil, "Declared output file or directory to retrieve")
	cmd.Flags().StringVar(&device, "device", "", "Pin execution to a specific registered device")
	cmd.Flags().BoolVar(&forceLocal, "local", false, "Force local execution")
	cmd.Flags().Int64Var(&ramMB, "ram-mb", 0, "Minimum free RAM (MB) required by workload")
	cmd.Flags().BoolVar(&requiresGPU, "gpu", false, "Workload requires a GPU")
	cmd.Flags().BoolVar(&allowSensitive, "allow-sensitive", false, "Explicitly permit staging sensitive paths (.env, keys, etc.)")
	cmd.Flags().BoolVar(&noFallback, "no-fallback", false, "Disable pre-execution safe local fallback")
	cmd.Flags().BoolVar(&keepRemote, "keep-remote-workdir", false, "Preserve remote temporary job directory for debugging")
	cmd.Flags().BoolVar(&explain, "explain", false, "Print placement rationale and timing summary")
	cmd.Flags().DurationVar(&timeout, "timeout", 0, "Execution timeout override (e.g. 5m)")
	return cmd
}

func newStatsCmd() *cobra.Command {
	var limit int
	cmd := &cobra.Command{
		Use:   "stats",
		Short: "Display execution history, device utilization, and measured benchmarks",
		RunE: func(cmd *cobra.Command, args []string) error {
			_, store, _, err := openEngine()
			if err != nil {
				return err
			}
			sum := store.Summarize(limit)
			if flagJSON {
				return writeJSON(cmd.OutOrStdout(), sum)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Total runs: %d (local: %d, remote: %d, succeeded: %d, pre-exec fallbacks: %d)\n",
				sum.TotalRuns, sum.LocalRuns, sum.RemoteRuns, sum.SuccessRuns, sum.FallbackRuns)
			fmt.Fprintf(cmd.OutOrStdout(), "Total exec time: %s | Total transfer time: %s\n",
				sum.TotalExecTime.Round(time.Millisecond), sum.TotalXferTime.Round(time.Millisecond))

			if len(sum.Recent) > 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "\nRecent runs:")
				tw := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 4, 2, ' ', 0)
				fmt.Fprintln(tw, "TIME\tSIGNATURE\tDEVICE\tEXIT\tEXEC\tXFER\tTOTAL")
				for _, r := range sum.Recent {
					fmt.Fprintf(tw, "%s\t%s\t%s\t%d\t%s\t%s\t%s\n",
						r.Timestamp.Format("2006-01-02 15:04:05"),
						r.Signature, r.SelectedDevice, r.ExitCode,
						r.ExecDuration.Round(time.Millisecond),
						r.TransferDuration.Round(time.Millisecond),
						r.TotalDuration.Round(time.Millisecond))
				}
				_ = tw.Flush()
			}
			return nil
		},
	}
	cmd.Flags().IntVar(&limit, "limit", 10, "Maximum number of recent runs to display")
	return cmd
}

func printPlan(w io.Writer, plan scheduler.PlacementPlan) {
	fmt.Fprintf(w, "Selected: %s (local=%v)\n", plan.SelectedDevice, plan.IsLocal)
	fmt.Fprintf(w, "Reason:   %s\n\n", plan.Reason)
	tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "DEVICE\tELIGIBLE\tCONNECT\tIN XFER\tEXEC EST\tOUT XFER\tTOTAL\tCONFIDENCE\tNOTES")
	for _, c := range plan.Candidates {
		notes := c.ComputeSource
		if !c.Eligible {
			notes = c.RejectReason
		} else if c.BandwidthSource != "" {
			notes = fmt.Sprintf("%s; bw=%s", c.ComputeSource, c.BandwidthSource)
		}
		fmt.Fprintf(tw, "%s\t%v\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n",
			c.Device, c.Eligible,
			c.ConnectOverhead.Round(time.Millisecond),
			c.InputTransferTime.Round(time.Millisecond),
			c.EstimatedExecTime.Round(time.Millisecond),
			c.OutputTransferTime.Round(time.Millisecond),
			c.TotalEstimatedTime.Round(time.Millisecond),
			c.EstimateConfidence,
			notes)
	}
	_ = tw.Flush()
}
