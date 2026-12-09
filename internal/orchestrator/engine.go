package orchestrator

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/WillcolsonRx/microcompute/internal/config"
	mcerrors "github.com/WillcolsonRx/microcompute/internal/errors"
	mcexec "github.com/WillcolsonRx/microcompute/internal/exec"
	"github.com/WillcolsonRx/microcompute/internal/history"
	"github.com/WillcolsonRx/microcompute/internal/network"
	"github.com/WillcolsonRx/microcompute/internal/profiler"
	"github.com/WillcolsonRx/microcompute/internal/scheduler"
	"github.com/WillcolsonRx/microcompute/internal/transfer"
	"github.com/WillcolsonRx/microcompute/internal/util"
	"github.com/WillcolsonRx/microcompute/pkg/sshutil"
	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

// Dialer abstracts SSH connection creation so tests can inject an in-memory or localhost SSH server.
type Dialer interface {
	Dial(alias string, timeout time.Duration) (sshutil.SSHClient, *ssh.Client, error)
}

// DefaultDialer connects via pkg/sshutil using ~/.ssh/config and ~/.ssh/known_hosts.
type DefaultDialer struct{}

// Dial establishes a native Go SSH connection to alias.
func (DefaultDialer) Dial(alias string, timeout time.Duration) (sshutil.SSHClient, *ssh.Client, error) {
	c, err := sshutil.Dial(alias, timeout)
	if err != nil {
		return nil, nil, err
	}
	return c, c.Client, nil
}

// RunRequest describes a `plan` or `run` invocation.
type RunRequest struct {
	WorkDir        string
	Command        []string
	Inputs         []string
	Outputs        []string
	RequiredRAMMB  int64
	RequiresGPU    bool
	ForceLocal     bool
	PreferredDev   string
	AllowedDevices []string
	AllowSensitive bool
	NoFallback     bool
	KeepRemoteDir  bool
	Explain        bool
	Timeout        time.Duration
}

// ProbedDevice pairs a configured device with live probe metrics and an optional active client.
type ProbedDevice struct {
	Name      string
	Config    config.Device
	Profile   profiler.DeviceProfile
	Network   network.Metrics
	Benchmark *history.DeviceBenchmark
	Client    sshutil.SSHClient
	RawSSH    *ssh.Client
}

// RunOutcome summarizes the completed execution and placement decision.
type RunOutcome struct {
	Plan             scheduler.PlacementPlan `json:"plan"`
	ExecutedOn       string                  `json:"executed_on"`
	IsLocal          bool                    `json:"is_local"`
	FallbackUsed     bool                    `json:"fallback_used,omitempty"`
	FallbackReason   string                  `json:"fallback_reason,omitempty"`
	ExitCode         int                     `json:"exit_code"`
	InputBytes       int64                   `json:"input_bytes"`
	OutputBytes      int64                   `json:"output_bytes"`
	ConnectDuration  time.Duration           `json:"connect_duration"`
	TransferDuration time.Duration           `json:"transfer_duration"`
	ExecDuration     time.Duration           `json:"exec_duration"`
	TotalDuration    time.Duration           `json:"total_duration"`
}

// Engine coordinates device discovery, profiling, placement, transfer, execution, and history.
type Engine struct {
	Config *config.GlobalConfig
	Store  *history.Store
	Dialer Dialer
}

// NewEngine creates an Engine using DefaultDialer when dialer is nil.
func NewEngine(cfg *config.GlobalConfig, store *history.Store, dialer Dialer) *Engine {
	if dialer == nil {
		dialer = DefaultDialer{}
	}
	return &Engine{
		Config: cfg,
		Store:  store,
		Dialer: dialer,
	}
}

// ProbeAll probes the local machine and configured remote devices concurrently.
// Callers must invoke Close on each ProbedDevice's Client when done.
func (e *Engine) ProbeAll(ctx context.Context, deviceFilter string) (profiler.DeviceProfile, []ProbedDevice) {
	localProf := profiler.ProfileLocal(ctx)

	names := make([]string, 0, len(e.Config.Devices))
	for name := range e.Config.Devices {
		if deviceFilter != "" && name != deviceFilter {
			continue
		}
		names = append(names, name)
	}
	sort.Strings(names)

	results := make([]ProbedDevice, len(names))
	var wg sync.WaitGroup
	for i, name := range names {
		wg.Add(1)
		go func(idx int, devName string) {
			defer wg.Done()
			devCfg := e.Config.Devices[devName]
			results[idx] = e.probeOne(ctx, devName, devCfg)
		}(i, name)
	}
	wg.Wait()
	return localProf, results
}

func (e *Engine) probeOne(ctx context.Context, name string, devCfg config.Device) ProbedDevice {
	pd := ProbedDevice{
		Name:   name,
		Config: devCfg,
		Profile: profiler.DeviceProfile{
			Name:      name,
			IsLocal:   devCfg.Local,
			Available: false,
			ProbedAt:  time.Now().UTC(),
		},
	}
	if e.Store != nil {
		if b, ok := e.Store.GetBenchmark(name); ok {
			copyB := b
			pd.Benchmark = &copyB
		}
	}
	if devCfg.Local {
		pd.Profile = profiler.ProfileLocal(ctx)
		pd.Profile.Name = name
		pd.Network = network.Metrics{LatencyKnown: true, Transport: "local"}
		return pd
	}

	timeout := e.Config.Defaults.ProbeTimeout
	if timeout <= 0 {
		timeout = 3 * time.Second
	}

	var client sshutil.SSHClient
	var rawSSH *ssh.Client
	var connAlias string
	var connLatency time.Duration
	var lastErr error

	for _, alias := range devCfg.SSH {
		start := time.Now()
		c, raw, err := e.Dialer.Dial(alias, timeout)
		if err == nil {
			client = c
			rawSSH = raw
			connAlias = alias
			connLatency = time.Since(start)
			break
		}
		lastErr = err
	}
	if client == nil {
		if lastErr != nil {
			pd.Profile.Error = util.RedactSecrets(lastErr.Error())
		} else {
			pd.Profile.Error = "no SSH aliases configured"
		}
		return pd
	}

	pd.Client = client
	pd.RawSSH = rawSSH
	probeCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	if rtt, err := network.MeasureLatency(probeCtx, client); err == nil {
		connLatency = rtt
	}
	pd.Network = network.Metrics{
		Latency:      connLatency,
		LatencyKnown: true,
		Transport:    network.ClassifyTransport(connAlias),
		ConnectedVia: connAlias,
	}

	prof := profiler.ProfileRemote(probeCtx, name, client)
	if devCfg.MaxRAMGB > 0 {
		capMB := int64(devCfg.MaxRAMGB * 1024)
		if prof.RAMAvailableMB == 0 || prof.RAMAvailableMB > capMB {
			prof.RAMAvailableMB = capMB
		}
		if prof.RAMTotalMB == 0 || prof.RAMTotalMB > capMB {
			prof.RAMTotalMB = capMB
		}
	}
	pd.Profile = prof
	return pd
}

// CloseProbed closes any open SSH connections held in probed devices.
func CloseProbed(devices []ProbedDevice) {
	for _, d := range devices {
		if d.Client != nil {
			_ = d.Client.Close()
		}
	}
}

// BuildPlan validates the workload, probes devices, and computes an explainable PlacementPlan
// without modifying remote state or executing the workload.
func (e *Engine) BuildPlan(ctx context.Context, req RunRequest) (scheduler.PlacementPlan, []transfer.DeclaredFile, []transfer.DeclaredFile, []ProbedDevice, error) {
	if len(req.Command) == 0 {
		return scheduler.PlacementPlan{}, nil, nil, nil, mcerrors.New(mcerrors.ErrValidation, "No command specified", "Provide a command after '--', e.g.: microcompute run -- make build")
	}
	workDir := req.WorkDir
	if workDir == "" {
		var err error
		workDir, err = os.Getwd()
		if err != nil {
			return scheduler.PlacementPlan{}, nil, nil, nil, err
		}
	}

	allowSens := req.AllowSensitive || e.Config.Defaults.AllowSensitive
	inputs, inputBytes, err := transfer.ResolveInputs(workDir, req.Inputs, allowSens)
	if err != nil {
		return scheduler.PlacementPlan{}, nil, nil, nil, mcerrors.WrapWithCode(err, mcerrors.ErrSecurity, "Input path validation failed", "Ensure all --input paths are inside the project directory and not sensitive keys/secrets.")
	}
	outputs, err := transfer.ResolveOutputs(workDir, req.Outputs)
	if err != nil {
		return scheduler.PlacementPlan{}, nil, nil, nil, mcerrors.WrapWithCode(err, mcerrors.ErrValidation, "Output path validation failed", "Ensure all --output paths stay inside the project directory.")
	}

	sig := history.CommandSignature(req.Command)
	estOutBytes := int64(0)
	outEstimated := false
	if len(outputs) > 0 {
		if inputBytes > 0 {
			estOutBytes = inputBytes
			outEstimated = true
		} else {
			estOutBytes = 1024 * 1024 // 1 MiB conservative placeholder when output declared with no input files
			outEstimated = true
		}
	}

	spec := scheduler.WorkloadSpec{
		Command:              req.Command,
		Signature:            sig,
		InputBytes:           inputBytes,
		EstimatedOutputBytes: estOutBytes,
		OutputEstimated:      outEstimated,
		RequiredRAMMB:        req.RequiredRAMMB,
		RequiresGPU:          req.RequiresGPU,
		ForceLocal:           req.ForceLocal,
		PreferredDevice:      req.PreferredDev,
	}

	allowedSet := make(map[string]bool, len(req.AllowedDevices))
	for _, d := range req.AllowedDevices {
		allowedSet[d] = true
	}
	if len(allowedSet) == 0 {
		if projCfg, found, projErr := config.LoadProject(workDir); projErr == nil && found && len(projCfg.Devices) > 0 {
			for _, d := range projCfg.Devices {
				allowedSet[d] = true
			}
		}
	}

	localProf, probed := e.ProbeAll(ctx, "")
	localCand := scheduler.CandidateDevice{Profile: localProf}
	if e.Store != nil {
		if b, ok := e.Store.GetBenchmark("local"); ok {
			copyB := b
			localCand.Benchmark = &copyB
		}
		if ws, ok := e.Store.LookupWorkload(sig, "local"); ok {
			copyW := ws
			localCand.HistStats = &copyW
		}
	}

	remotes := make([]scheduler.CandidateDevice, 0, len(probed))
	for _, p := range probed {
		if p.Config.Local {
			continue
		}
		if len(allowedSet) > 0 && !allowedSet[p.Name] && p.Name != req.PreferredDev {
			continue
		}
		cand := scheduler.CandidateDevice{
			Profile:    p.Profile,
			Network:    p.Network,
			Benchmark:  p.Benchmark,
			CostWeight: p.Config.CostWeight,
		}
		if e.Store != nil {
			if ws, ok := e.Store.LookupWorkload(sig, p.Name); ok {
				copyW := ws
				cand.HistStats = &copyW
			}
		}
		remotes = append(remotes, cand)
	}

	plan := scheduler.Decide(spec, localCand, remotes, scheduler.PolicyFromConfig(e.Config.Defaults))
	return plan, inputs, outputs, probed, nil
}

// Run executes the full 12-step MicroCompute lifecycle.
func (e *Engine) Run(ctx context.Context, req RunRequest, stdout, stderr io.Writer) (RunOutcome, error) {
	totalStart := time.Now()
	if req.WorkDir == "" {
		wd, err := os.Getwd()
		if err != nil {
			return RunOutcome{}, err
		}
		req.WorkDir = wd
	}

	execTimeout := req.Timeout
	if execTimeout <= 0 {
		execTimeout = e.Config.Defaults.ExecTimeout
	}
	if execTimeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, execTimeout)
		defer cancel()
	}

	plan, inputs, outputs, probed, err := e.BuildPlan(ctx, req)
	defer CloseProbed(probed)
	if err != nil {
		return RunOutcome{}, err
	}

	var inputBytes int64
	for _, in := range inputs {
		inputBytes += in.Size
	}

	outcome := RunOutcome{
		Plan:       plan,
		ExecutedOn: plan.SelectedDevice,
		IsLocal:    plan.IsLocal,
		InputBytes: inputBytes,
	}

	if req.PreferredDev != "" && plan.IsLocal && !req.ForceLocal {
		// Explicit --device was requested, check whether it failed validation/availability
		var found bool
		for _, c := range plan.Candidates {
			if c.Device == req.PreferredDev {
				found = true
				if !c.Eligible {
					return outcome, mcerrors.New(mcerrors.ErrSSH,
						fmt.Sprintf("Requested device %q is not eligible: %s", req.PreferredDev, c.RejectReason),
						"Run 'microcompute doctor' or 'microcompute devices' to inspect device availability.")
				}
			}
		}
		if !found {
			return outcome, mcerrors.New(mcerrors.ErrHostNotFound,
				fmt.Sprintf("Device %q is not registered", req.PreferredDev),
				"Register it with: microcompute device add <name> <user@host>")
		}
	}

	if plan.IsLocal {
		code, execDur, execErr := mcexec.RunLocal(ctx, req.Command, req.WorkDir, stdout, stderr)
		outcome.ExitCode = code
		outcome.ExecDuration = execDur
		outcome.TotalDuration = time.Since(totalStart)
		e.recordHistory(req, outcome)
		return outcome, execErr
	}

	// Find active SSH connection for the chosen remote device.
	var target *ProbedDevice
	for i := range probed {
		if probed[i].Name == plan.SelectedDevice {
			target = &probed[i]
			break
		}
	}

	allowPreExecFallback := !req.NoFallback && req.PreferredDev == "" && e.Config.Defaults.LocalFallback.Enabled()

	if target == nil || target.Client == nil || target.RawSSH == nil {
		if allowPreExecFallback {
			return e.runSafeFallback(ctx, req, outcome, totalStart, "remote SSH connection unavailable", stdout, stderr)
		}
		return outcome, mcerrors.New(mcerrors.ErrSSH,
			fmt.Sprintf("Selected device %q has no active SSH connection", plan.SelectedDevice),
			"Verify SSH access with 'microcompute doctor'.")
	}

	sftpClient, err := sftp.NewClient(target.RawSSH)
	if err != nil {
		if allowPreExecFallback {
			return e.runSafeFallback(ctx, req, outcome, totalStart, "failed to open SFTP session: "+err.Error(), stdout, stderr)
		}
		return outcome, mcerrors.WrapWithCode(err, mcerrors.ErrTransfer,
			fmt.Sprintf("Couldn't start SFTP subsystem on %q", target.Name),
			"Ensure SFTP is enabled in sshd_config on the remote host.")
	}
	defer sftpClient.Close()

	jobID := mcexec.NewJobID()
	remoteJobDir := mcexec.RemoteJobDir(target.Config.WorkDir, jobID)
	if !req.KeepRemoteDir {
		defer func() {
			_ = mcexec.CleanupRemoteDir(target.Client, remoteJobDir)
		}()
	}

	allowSens := req.AllowSensitive || e.Config.Defaults.AllowSensitive
	stageStats, err := transfer.StageInputs(ctx, sftpClient, remoteJobDir, inputs, allowSens)
	if err != nil {
		if allowPreExecFallback && ctx.Err() == nil {
			return e.runSafeFallback(ctx, req, outcome, totalStart, "input staging failed before execution: "+err.Error(), stdout, stderr)
		}
		return outcome, mcerrors.WrapWithCode(err, mcerrors.ErrTransfer,
			fmt.Sprintf("Failed to stage declared inputs to %q", target.Name),
			"Check remote disk space and file permissions.")
	}
	outcome.TransferDuration += stageStats.Duration

	// PhaseExec begins here: NO automatic local fallback after remote command starts!
	code, execDur, execErr := mcexec.RunRemote(ctx, target.Client, remoteJobDir, req.Command, stdout, stderr)
	outcome.ExecDuration = execDur
	outcome.ExitCode = code

	if execErr != nil {
		outcome.TotalDuration = time.Since(totalStart)
		e.recordHistory(req, outcome)
		return outcome, mcerrors.WrapWithCode(execErr, mcerrors.ErrExec,
			fmt.Sprintf("Remote execution failed on %q", target.Name),
			"Remote execution may have produced side effects; not falling back automatically.")
	}

	if len(outputs) > 0 && code == 0 {
		pullStats, pullErr := transfer.RetrieveOutputs(ctx, sftpClient, req.WorkDir, remoteJobDir, outputs)
		outcome.TransferDuration += pullStats.Duration
		outcome.OutputBytes = pullStats.Bytes
		if pullErr != nil {
			outcome.TotalDuration = time.Since(totalStart)
			e.recordHistory(req, outcome)
			return outcome, mcerrors.WrapWithCode(pullErr, mcerrors.ErrTransfer,
				fmt.Sprintf("Failed to retrieve declared outputs from %q", target.Name),
				"Verify the command produced the expected --output path(s).")
		}
	}

	outcome.TotalDuration = time.Since(totalStart)
	e.recordHistory(req, outcome)
	return outcome, nil
}

func (e *Engine) runSafeFallback(ctx context.Context, req RunRequest, outcome RunOutcome, totalStart time.Time, reason string, stdout, stderr io.Writer) (RunOutcome, error) {
	outcome.ExecutedOn = "local"
	outcome.IsLocal = true
	outcome.FallbackUsed = true
	outcome.FallbackReason = reason
	_, _ = fmt.Fprintf(stderr, "[microcompute] Safe pre-exec fallback to local: %s\n", reason)
	code, execDur, err := mcexec.RunLocal(ctx, req.Command, req.WorkDir, stdout, stderr)
	outcome.ExitCode = code
	outcome.ExecDuration = execDur
	outcome.TotalDuration = time.Since(totalStart)
	e.recordHistory(req, outcome)
	return outcome, err
}

func (e *Engine) recordHistory(req RunRequest, outcome RunOutcome) {
	if e.Store == nil {
		return
	}
	rec := history.RunRecord{
		ID:               mcexec.NewJobID(),
		Timestamp:        time.Now().UTC(),
		Signature:        history.CommandSignature(req.Command),
		Command:          req.Command,
		SelectedDevice:   outcome.ExecutedOn,
		IsLocal:          outcome.IsLocal,
		PlacementReason:  outcome.Plan.Reason,
		FallbackUsed:     outcome.FallbackUsed,
		InputBytes:       outcome.InputBytes,
		OutputBytes:      outcome.OutputBytes,
		ConnectDuration:  outcome.ConnectDuration,
		TransferDuration: outcome.TransferDuration,
		ExecDuration:     outcome.ExecDuration,
		TotalDuration:    outcome.TotalDuration,
		EstimatedLocal:   outcome.Plan.LocalEstimate.TotalEstimatedTime,
		ExitCode:         outcome.ExitCode,
		Success:          outcome.ExitCode == 0,
	}
	_ = e.Store.RecordRun(rec)
}

// BenchmarkLocal runs a deterministic multi-core SHA-256 micro-benchmark for 250ms.
func BenchmarkLocal() history.DeviceBenchmark {
	workers := runtime.NumCPU()
	if workers < 1 {
		workers = 1
	}
	var mu sync.Mutex
	var totalHashes int64
	stopAt := time.Now().Add(250 * time.Millisecond)

	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			buf := []byte(fmt.Sprintf("microcompute-bench-payload-%d", id))
			var count int64
			for time.Now().Before(stopAt) {
				sum := sha256.Sum256(buf)
				buf[0] = sum[0]
				count++
			}
			mu.Lock()
			totalHashes += count
			mu.Unlock()
		}(w)
	}
	wg.Wait()

	return history.DeviceBenchmark{
		Device:            "local",
		MeasuredAt:        time.Now().UTC(),
		CPUScoreOpsPerSec: float64(totalHashes) / 0.25,
	}
}

// BenchmarkRemote measures SSH latency, SFTP upload/download throughput, and remote CPU speed (if sha256sum/openssl is present).
func (e *Engine) BenchmarkRemote(ctx context.Context, name string, payloadBytes int) (history.DeviceBenchmark, error) {
	devCfg, ok := e.Config.Devices[name]
	if !ok {
		return history.DeviceBenchmark{}, fmt.Errorf("device %q is not registered", name)
	}
	if devCfg.Local {
		b := BenchmarkLocal()
		b.Device = name
		return b, nil
	}
	pd := e.probeOne(ctx, name, devCfg)
	if pd.Client == nil || pd.RawSSH == nil {
		return history.DeviceBenchmark{}, fmt.Errorf("unreachable: %s", pd.Profile.Error)
	}
	defer pd.Client.Close()

	b := history.DeviceBenchmark{
		Device:     name,
		MeasuredAt: time.Now().UTC(),
		Latency:    pd.Network.Latency,
	}

	sftpClient, err := sftp.NewClient(pd.RawSSH)
	if err != nil {
		return b, fmt.Errorf("open SFTP: %w", err)
	}
	defer sftpClient.Close()

	benchDir := mcexec.RemoteJobDir(devCfg.WorkDir, "mc-bench")
	upBps, downBps, err := network.MeasureSFTPThroughput(ctx, sftpClient, benchDir, payloadBytes)
	_ = mcexec.CleanupRemoteDir(pd.Client, benchDir)
	if err != nil {
		return b, err
	}
	b.UploadBytesPerSec = upBps
	b.DownloadBytesPerSec = downBps

	// Lightweight remote CPU throughput probe (hashes 8MB via dd+sha256sum if available).
	var out, errBuf strings.Builder
	cpuCmd := `t0=$(date +%s%N 2>/dev/null || echo 0); dd if=/dev/zero bs=1048576 count=16 2>/dev/null | (sha256sum >/dev/null 2>&1 || shasum -a 256 >/dev/null 2>&1); t1=$(date +%s%N 2>/dev/null || echo 0); echo "$t0 $t1"`
	code, err := pd.Client.ExecStreamContext(ctx, cpuCmd, &out, &errBuf)
	if err == nil && code == 0 {
		fields := strings.Fields(out.String())
		if len(fields) == 2 {
			t0, err0 := strconv.ParseInt(fields[0], 10, 64)
			t1, err1 := strconv.ParseInt(fields[1], 10, 64)
			if err0 == nil && err1 == nil && t1 > t0 && t0 > 0 {
				sec := float64(t1-t0) / 1e9
				if sec > 0 {
					// Normalize 16 MiB / 32-byte block ops for relative score
					b.CPUScoreOpsPerSec = float64(16*1024*1024/32) / sec
				}
			}
		}
	}
	return b, nil
}
