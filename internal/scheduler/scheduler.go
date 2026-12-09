package scheduler

import (
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/microcompute/microcompute/internal/config"
	"github.com/microcompute/microcompute/internal/history"
	"github.com/microcompute/microcompute/internal/network"
	"github.com/microcompute/microcompute/internal/profiler"
)

const (
	defaultColdStartLocalExec    = 10 * time.Second
	defaultColdStartConnect      = 150 * time.Millisecond
	defaultColdStartLANBps       = 25.0 * 1024 * 1024
	defaultColdStartTailscaleBps = 5.0 * 1024 * 1024
)

// WorkloadSpec describes the computational and data-transfer characteristics of a command.
type WorkloadSpec struct {
	Command              []string `json:"command"`
	Signature            string   `json:"signature"`
	InputBytes           int64    `json:"input_bytes"`
	EstimatedOutputBytes int64    `json:"estimated_output_bytes"`
	OutputEstimated      bool     `json:"output_estimated"`
	RequiredRAMMB        int64    `json:"required_ram_mb,omitempty"`
	RequiresGPU          bool     `json:"requires_gpu,omitempty"`
	ForceLocal           bool     `json:"force_local,omitempty"`
	PreferredDevice      string   `json:"preferred_device,omitempty"`
}

// CandidateDevice pairs live hardware/network probes with historical performance data.
type CandidateDevice struct {
	Profile    profiler.DeviceProfile   `json:"profile"`
	Network    network.Metrics          `json:"network"`
	Benchmark  *history.DeviceBenchmark `json:"benchmark,omitempty"`
	HistStats  *history.WorkloadStats   `json:"hist_stats,omitempty"`
	CostWeight float64                  `json:"cost_weight,omitempty"`
	QueueDelay time.Duration            `json:"queue_delay,omitempty"`
}

// CostBreakdown explains each component of the completion-time estimate for one device.
type CostBreakdown struct {
	Device             string        `json:"device"`
	IsLocal            bool          `json:"is_local"`
	Eligible           bool          `json:"eligible"`
	RejectReason       string        `json:"reject_reason,omitempty"`
	ConnectOverhead    time.Duration `json:"connect_overhead"`
	InputTransferTime  time.Duration `json:"input_transfer_time"`
	QueueDelay         time.Duration `json:"queue_delay"`
	EstimatedExecTime  time.Duration `json:"estimated_exec_time"`
	OutputTransferTime time.Duration `json:"output_transfer_time"`
	TotalEstimatedTime time.Duration `json:"total_estimated_time"`
	WeightedScore      float64       `json:"weighted_score_ms"`
	EstimateConfidence string        `json:"estimate_confidence"`
	BandwidthSource    string        `json:"bandwidth_source,omitempty"`
	ComputeSource      string        `json:"compute_source,omitempty"`
	EffectiveFreeCores float64       `json:"effective_free_cores,omitempty"`
}

// PlacementPlan is the complete, explainable result of evaluating local and remote candidates.
type PlacementPlan struct {
	SelectedDevice string          `json:"selected_device"`
	IsLocal        bool            `json:"is_local"`
	Reason         string          `json:"reason"`
	SpeedupRatio   float64         `json:"speedup_ratio"`
	TimeSaved      time.Duration   `json:"time_saved"`
	LocalEstimate  CostBreakdown   `json:"local_estimate"`
	Candidates     []CostBreakdown `json:"candidates"`
}

// Policy encapsulates configurable decision thresholds for placement.
type Policy struct {
	MinSpeedupRatio float64
	MinBenefit      time.Duration
}

// PolicyFromConfig constructs a Policy from global defaults.
func PolicyFromConfig(d config.DefaultsConfig) Policy {
	ratio := d.MinSpeedupRatio
	if ratio < 1.0 {
		ratio = 1.15
	}
	return Policy{
		MinSpeedupRatio: ratio,
		MinBenefit:      d.MinBenefit,
	}
}

// Decide evaluates the local machine and all remote candidates and returns an explainable PlacementPlan.
func Decide(spec WorkloadSpec, local CandidateDevice, remotes []CandidateDevice, policy Policy) PlacementPlan {
	if policy.MinSpeedupRatio < 1.0 {
		policy.MinSpeedupRatio = 1.0
	}
	if spec.Signature == "" && len(spec.Command) > 0 {
		spec.Signature = history.CommandSignature(spec.Command)
	}

	localCost := estimateLocal(spec, local)
	allCosts := make([]CostBreakdown, 0, 1+len(remotes))
	allCosts = append(allCosts, localCost)

	if spec.ForceLocal {
		for _, r := range remotes {
			allCosts = append(allCosts, estimateRemote(spec, local, localCost, r))
		}
		return PlacementPlan{
			SelectedDevice: localCost.Device,
			IsLocal:        true,
			Reason:         "forced local execution (--local)",
			SpeedupRatio:   1.0,
			LocalEstimate:  localCost,
			Candidates:     allCosts,
		}
	}

	var bestRemote *CostBreakdown
	var preferredBreakdown *CostBreakdown

	for _, r := range remotes {
		rc := estimateRemote(spec, local, localCost, r)
		allCosts = append(allCosts, rc)

		if spec.PreferredDevice != "" && r.Profile.Name == spec.PreferredDevice {
			copyRC := rc
			preferredBreakdown = &copyRC
		}

		if !rc.Eligible {
			continue
		}
		if bestRemote == nil || rc.WeightedScore < bestRemote.WeightedScore {
			copyRC := rc
			bestRemote = &copyRC
		}
	}

	sort.SliceStable(allCosts[1:], func(i, j int) bool {
		a, b := allCosts[1+i], allCosts[1+j]
		if a.Eligible != b.Eligible {
			return a.Eligible
		}
		if a.WeightedScore != b.WeightedScore {
			return a.WeightedScore < b.WeightedScore
		}
		return a.Device < b.Device
	})

	if spec.PreferredDevice != "" {
		if preferredBreakdown == nil {
			return PlacementPlan{
				SelectedDevice: localCost.Device,
				IsLocal:        true,
				Reason:         fmt.Sprintf("requested device %q is not configured; falling back to local", spec.PreferredDevice),
				SpeedupRatio:   1.0,
				LocalEstimate:  localCost,
				Candidates:     allCosts,
			}
		}
		if !preferredBreakdown.Eligible {
			return PlacementPlan{
				SelectedDevice: localCost.Device,
				IsLocal:        true,
				Reason:         fmt.Sprintf("requested device %q is ineligible (%s); falling back to local", spec.PreferredDevice, preferredBreakdown.RejectReason),
				SpeedupRatio:   1.0,
				LocalEstimate:  localCost,
				Candidates:     allCosts,
			}
		}
		ratio := safeRatio(localCost.TotalEstimatedTime, preferredBreakdown.TotalEstimatedTime)
		return PlacementPlan{
			SelectedDevice: preferredBreakdown.Device,
			IsLocal:        false,
			Reason:         fmt.Sprintf("explicitly pinned to device %q (--device)", preferredBreakdown.Device),
			SpeedupRatio:   ratio,
			TimeSaved:      localCost.TotalEstimatedTime - preferredBreakdown.TotalEstimatedTime,
			LocalEstimate:  localCost,
			Candidates:     allCosts,
		}
	}

	if !localCost.Eligible {
		if bestRemote != nil {
			return PlacementPlan{
				SelectedDevice: bestRemote.Device,
				IsLocal:        false,
				Reason:         fmt.Sprintf("local device ineligible (%s); selected %s", localCost.RejectReason, bestRemote.Device),
				SpeedupRatio:   safeRatio(localCost.TotalEstimatedTime, bestRemote.TotalEstimatedTime),
				TimeSaved:      localCost.TotalEstimatedTime - bestRemote.TotalEstimatedTime,
				LocalEstimate:  localCost,
				Candidates:     allCosts,
			}
		}
		return PlacementPlan{
			SelectedDevice: localCost.Device,
			IsLocal:        true,
			Reason:         fmt.Sprintf("no eligible remote device available and local reported constraint (%s)", localCost.RejectReason),
			SpeedupRatio:   1.0,
			LocalEstimate:  localCost,
			Candidates:     allCosts,
		}
	}

	if bestRemote == nil {
		return PlacementPlan{
			SelectedDevice: localCost.Device,
			IsLocal:        true,
			Reason:         "no eligible remote devices available; executing locally",
			SpeedupRatio:   1.0,
			LocalEstimate:  localCost,
			Candidates:     allCosts,
		}
	}

	saved := localCost.TotalEstimatedTime - bestRemote.TotalEstimatedTime
	ratio := safeRatio(localCost.TotalEstimatedTime, bestRemote.TotalEstimatedTime)

	if saved < policy.MinBenefit || ratio < policy.MinSpeedupRatio {
		reason := fmt.Sprintf(
			"local execution wins (local=%s vs best remote %s=%s; speedup %.2fx below threshold %.2fx / min benefit %s)",
			localCost.TotalEstimatedTime.Round(time.Millisecond),
			bestRemote.Device,
			bestRemote.TotalEstimatedTime.Round(time.Millisecond),
			ratio,
			policy.MinSpeedupRatio,
			policy.MinBenefit,
		)
		if bestRemote.InputTransferTime+bestRemote.OutputTransferTime+bestRemote.ConnectOverhead > bestRemote.EstimatedExecTime {
			reason = fmt.Sprintf(
				"local execution wins: data transfer & connection overhead (%s) outweigh remote execution savings on %s",
				(bestRemote.InputTransferTime + bestRemote.OutputTransferTime + bestRemote.ConnectOverhead).Round(time.Millisecond),
				bestRemote.Device,
			)
		}
		return PlacementPlan{
			SelectedDevice: localCost.Device,
			IsLocal:        true,
			Reason:         reason,
			SpeedupRatio:   ratio,
			TimeSaved:      saved,
			LocalEstimate:  localCost,
			Candidates:     allCosts,
		}
	}

	return PlacementPlan{
		SelectedDevice: bestRemote.Device,
		IsLocal:        false,
		Reason: fmt.Sprintf(
			"selected %s: estimated %s vs local %s (%.2fx faster, saves %s; %s)",
			bestRemote.Device,
			bestRemote.TotalEstimatedTime.Round(time.Millisecond),
			localCost.TotalEstimatedTime.Round(time.Millisecond),
			ratio,
			saved.Round(time.Millisecond),
			bestRemote.EstimateConfidence,
		),
		SpeedupRatio:  ratio,
		TimeSaved:     saved,
		LocalEstimate: localCost,
		Candidates:    allCosts,
	}
}

func estimateLocal(spec WorkloadSpec, local CandidateDevice) CostBreakdown {
	freeCores, coresKnown := local.Profile.EffectiveFreeCores()
	cb := CostBreakdown{
		Device:             "local",
		IsLocal:            true,
		Eligible:           true,
		EffectiveFreeCores: freeCores,
	}
	if spec.RequiredRAMMB > 0 && local.Profile.RAMAvailableMB > 0 && local.Profile.RAMAvailableMB < spec.RequiredRAMMB {
		cb.Eligible = false
		cb.RejectReason = fmt.Sprintf("insufficient local RAM (%d MB available < %d MB required)", local.Profile.RAMAvailableMB, spec.RequiredRAMMB)
	}
	if spec.RequiresGPU && local.Profile.GPUKnown && local.Profile.GPU == nil {
		cb.Eligible = false
		cb.RejectReason = "workload requires GPU and local machine has none"
	}

	if local.HistStats != nil && local.HistStats.Samples > 0 {
		cb.EstimatedExecTime = local.HistStats.AvgExec
		cb.EstimateConfidence = "measured"
		cb.ComputeSource = fmt.Sprintf("historical (%d runs)", local.HistStats.Samples)
	} else {
		base := defaultColdStartLocalExec
		if spec.InputBytes > 0 {
			mb := float64(spec.InputBytes) / (1024 * 1024)
			base += time.Duration(mb * 20 * float64(time.Millisecond))
		}
		if coresKnown && freeCores < 2.0 {
			base = time.Duration(float64(base) * (2.0 / math.Max(0.5, freeCores)))
		}
		cb.EstimatedExecTime = base
		cb.EstimateConfidence = "cold-start"
		if coresKnown {
			cb.ComputeSource = fmt.Sprintf("cold-start heuristic (%.1f free cores)", freeCores)
		} else {
			cb.ComputeSource = "cold-start heuristic (CPU unknown)"
		}
	}

	cb.TotalEstimatedTime = cb.EstimatedExecTime
	cb.WeightedScore = float64(cb.TotalEstimatedTime.Milliseconds())
	return cb
}

func estimateRemote(spec WorkloadSpec, local CandidateDevice, localCost CostBreakdown, remote CandidateDevice) CostBreakdown {
	freeCores, coresKnown := remote.Profile.EffectiveFreeCores()
	cb := CostBreakdown{
		Device:             remote.Profile.Name,
		IsLocal:            false,
		Eligible:           true,
		QueueDelay:         remote.QueueDelay,
		EffectiveFreeCores: freeCores,
	}

	if !remote.Profile.Available {
		cb.Eligible = false
		cb.RejectReason = "device unreachable"
		if remote.Profile.Error != "" {
			cb.RejectReason = "device unreachable: " + remote.Profile.Error
		}
		return cb
	}
	if remote.Profile.Busy && remote.QueueDelay == 0 {
		cb.Eligible = false
		cb.RejectReason = "device is currently busy/locked"
		return cb
	}
	if spec.RequiredRAMMB > 0 && remote.Profile.RAMAvailableMB > 0 && remote.Profile.RAMAvailableMB < spec.RequiredRAMMB {
		cb.Eligible = false
		cb.RejectReason = fmt.Sprintf("insufficient RAM (%d MB available < %d MB required)", remote.Profile.RAMAvailableMB, spec.RequiredRAMMB)
		return cb
	}
	if spec.RequiresGPU && remote.Profile.GPUKnown && remote.Profile.GPU == nil {
		cb.Eligible = false
		cb.RejectReason = "requires GPU, device has none"
		return cb
	}

	if remote.Network.LatencyKnown && remote.Network.Latency > 0 {
		cb.ConnectOverhead = remote.Network.Latency * 2
	} else if remote.Benchmark != nil && remote.Benchmark.Latency > 0 {
		cb.ConnectOverhead = remote.Benchmark.Latency * 2
	} else {
		cb.ConnectOverhead = defaultColdStartConnect
	}

	upBps, downBps, bwSource := resolveBandwidth(remote)
	cb.BandwidthSource = bwSource
	if spec.InputBytes > 0 {
		cb.InputTransferTime = durationFromBytes(spec.InputBytes, upBps)
	}
	if spec.EstimatedOutputBytes > 0 {
		cb.OutputTransferTime = durationFromBytes(spec.EstimatedOutputBytes, downBps)
	}

	execDur, compSource, conf := estimateRemoteExec(spec, local, localCost, remote, freeCores, coresKnown)
	cb.EstimatedExecTime = execDur
	cb.ComputeSource = compSource
	if bwSource == "measured" && conf == "measured" {
		cb.EstimateConfidence = "measured"
	} else if conf == "measured" || bwSource == "measured" || bwSource == "benchmark" {
		cb.EstimateConfidence = "hybrid"
	} else {
		cb.EstimateConfidence = "cold-start"
	}

	cb.TotalEstimatedTime = cb.ConnectOverhead + cb.InputTransferTime + cb.QueueDelay + cb.EstimatedExecTime + cb.OutputTransferTime
	weight := remote.CostWeight
	if weight <= 0 {
		weight = 1.0
	}
	cb.WeightedScore = float64(cb.TotalEstimatedTime.Milliseconds()) * weight
	return cb
}

func resolveBandwidth(remote CandidateDevice) (upBps, downBps float64, source string) {
	if remote.Network.BandwidthKnown && remote.Network.UploadBytesPerSec > 0 {
		down := remote.Network.DownloadBytesPerSec
		if down <= 0 {
			down = remote.Network.UploadBytesPerSec
		}
		return remote.Network.UploadBytesPerSec, down, "measured"
	}
	if remote.Benchmark != nil && remote.Benchmark.UploadBytesPerSec > 0 {
		down := remote.Benchmark.DownloadBytesPerSec
		if down <= 0 {
			down = remote.Benchmark.UploadBytesPerSec
		}
		return remote.Benchmark.UploadBytesPerSec, down, "benchmark"
	}
	if remote.Network.Transport == "tailscale" {
		return defaultColdStartTailscaleBps, defaultColdStartTailscaleBps, "cold-start-tailscale-heuristic"
	}
	return defaultColdStartLANBps, defaultColdStartLANBps, "cold-start-ssh-heuristic"
}

func estimateRemoteExec(spec WorkloadSpec, local CandidateDevice, localCost CostBreakdown, remote CandidateDevice, remoteFree float64, remoteKnown bool) (time.Duration, string, string) {
	if remote.HistStats != nil && remote.HistStats.Samples > 0 {
		return remote.HistStats.AvgExec, fmt.Sprintf("historical (%d runs)", remote.HistStats.Samples), "measured"
	}

	if local.Benchmark != nil && local.Benchmark.CPUScoreOpsPerSec > 0 &&
		remote.Benchmark != nil && remote.Benchmark.CPUScoreOpsPerSec > 0 {
		ratio := remote.Benchmark.CPUScoreOpsPerSec / local.Benchmark.CPUScoreOpsPerSec
		if remoteKnown && remote.Profile.CPUCores > 0 {
			loadFactor := remoteFree / float64(remote.Profile.CPUCores)
			ratio *= math.Max(0.25, math.Min(1.0, loadFactor))
		}
		ratio = math.Max(0.1, math.Min(16.0, ratio))
		est := time.Duration(float64(localCost.EstimatedExecTime) / ratio)
		return est, fmt.Sprintf("benchmarked-cpu (%.2fx)", ratio), "hybrid"
	}

	localFree, localKnown := local.Profile.EffectiveFreeCores()
	if localKnown && remoteKnown && localFree > 0 && remoteFree > 0 {
		ratio := remoteFree / localFree
		if spec.RequiresGPU && remote.Profile.GPU != nil && local.Profile.GPU == nil {
			ratio *= 4.0
		}
		ratio = math.Max(0.2, math.Min(12.0, ratio))
		est := time.Duration(float64(localCost.EstimatedExecTime) / ratio)
		return est, fmt.Sprintf("core-ratio-heuristic (%.2fx free cores)", ratio), "cold-start"
	}

	return localCost.EstimatedExecTime, "unknown-capacity-parity", "unknown"
}

func durationFromBytes(bytes int64, bps float64) time.Duration {
	if bytes <= 0 || bps <= 0 {
		return 0
	}
	secs := float64(bytes) / bps
	return time.Duration(secs * float64(time.Second))
}

func safeRatio(localDur, remoteDur time.Duration) float64 {
	if remoteDur <= 0 {
		return 1.0
	}
	return float64(localDur) / float64(remoteDur)
}
