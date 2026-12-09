package history

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/WillcolsonRx/microcompute/internal/config"
)

const maxRecords = 1000

// RunRecord captures one completed workload execution for historical profiling and stats.
type RunRecord struct {
	ID               string        `json:"id"`
	Timestamp        time.Time     `json:"timestamp"`
	Signature        string        `json:"signature"`
	Command          []string      `json:"command"`
	SelectedDevice   string        `json:"selected_device"`
	IsLocal          bool          `json:"is_local"`
	PlacementReason  string        `json:"placement_reason"`
	FallbackUsed     bool          `json:"fallback_used,omitempty"`
	InputBytes       int64         `json:"input_bytes"`
	OutputBytes      int64         `json:"output_bytes"`
	ConnectDuration  time.Duration `json:"connect_duration"`
	TransferDuration time.Duration `json:"transfer_duration"`
	ExecDuration     time.Duration `json:"exec_duration"`
	TotalDuration    time.Duration `json:"total_duration"`
	EstimatedLocal   time.Duration `json:"estimated_local,omitempty"`
	EstimatedChosen  time.Duration `json:"estimated_chosen,omitempty"`
	ExitCode         int           `json:"exit_code"`
	Success          bool          `json:"success"`
}

// DeviceBenchmark stores the latest measured CPU and SFTP network benchmark for a device.
type DeviceBenchmark struct {
	Device              string        `json:"device"`
	MeasuredAt          time.Time     `json:"measured_at"`
	CPUScoreOpsPerSec   float64       `json:"cpu_score_ops_per_sec,omitempty"`
	Latency             time.Duration `json:"latency,omitempty"`
	UploadBytesPerSec   float64       `json:"upload_bytes_per_sec,omitempty"`
	DownloadBytesPerSec float64       `json:"download_bytes_per_sec,omitempty"`
}

// WorkloadStats summarizes historical execution performance on a specific device.
type WorkloadStats struct {
	Signature   string        `json:"signature"`
	Device      string        `json:"device"`
	Samples     int           `json:"samples"`
	SuccessRate float64       `json:"success_rate"`
	AvgExec     time.Duration `json:"avg_exec"`
	MinExec     time.Duration `json:"min_exec"`
	MaxExec     time.Duration `json:"max_exec"`
	LastRunAt   time.Time     `json:"last_run_at"`
}

type statsFile struct {
	Version    int                        `json:"version"`
	Benchmarks map[string]DeviceBenchmark `json:"benchmarks"`
	Runs       []RunRecord                `json:"runs"`
}

// Store persists execution history and benchmark measurements safely to disk.
type Store struct {
	mu   sync.Mutex
	path string
	data statsFile
}

// CommandSignature derives a normalized workload identifier from argv.
func CommandSignature(argv []string) string {
	if len(argv) == 0 {
		return ""
	}
	base := filepath.Base(argv[0])
	if len(argv) == 1 {
		return base
	}
	second := argv[1]
	if !strings.HasPrefix(second, "-") && !strings.ContainsAny(second, "/\\") {
		return base + " " + second
	}
	return base
}

// DefaultStorePath returns ~/.microcompute/stats.json (respecting MICROCOMPUTE_HOME).
func DefaultStorePath() (string, error) {
	dir, err := config.HomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "stats.json"), nil
}

// Open loads or initializes the stats store at path (or DefaultStorePath if empty).
func Open(path string) (*Store, error) {
	if path == "" {
		var err error
		path, err = DefaultStorePath()
		if err != nil {
			return nil, err
		}
	}
	s := &Store{
		path: path,
		data: statsFile{
			Version:    1,
			Benchmarks: make(map[string]DeviceBenchmark),
			Runs:       []RunRecord{},
		},
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return s, nil
		}
		return nil, fmt.Errorf("read stats store %s: %w", path, err)
	}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &s.data); err != nil {
			return nil, fmt.Errorf("parse stats store %s: %w", path, err)
		}
		if s.data.Benchmarks == nil {
			s.data.Benchmarks = make(map[string]DeviceBenchmark)
		}
	}
	return s, nil
}

// RecordRun appends a run record and persists the store.
func (s *Store) RecordRun(rec RunRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if rec.Timestamp.IsZero() {
		rec.Timestamp = time.Now().UTC()
	}
	if rec.Signature == "" {
		rec.Signature = CommandSignature(rec.Command)
	}
	s.data.Runs = append(s.data.Runs, rec)
	if len(s.data.Runs) > maxRecords {
		s.data.Runs = s.data.Runs[len(s.data.Runs)-maxRecords:]
	}
	return s.saveLocked()
}

// SaveBenchmark stores or updates the benchmark for a device.
func (s *Store) SaveBenchmark(b DeviceBenchmark) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if b.MeasuredAt.IsZero() {
		b.MeasuredAt = time.Now().UTC()
	}
	s.data.Benchmarks[b.Device] = b
	return s.saveLocked()
}

// GetBenchmark returns the stored benchmark for a device, if present.
func (s *Store) GetBenchmark(device string) (DeviceBenchmark, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, ok := s.data.Benchmarks[device]
	return b, ok
}

// AllBenchmarks returns a copy of all stored device benchmarks.
func (s *Store) AllBenchmarks() map[string]DeviceBenchmark {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[string]DeviceBenchmark, len(s.data.Benchmarks))
	for k, v := range s.data.Benchmarks {
		out[k] = v
	}
	return out
}

// LookupWorkload returns historical execution stats for (signature, device) from successful runs.
func (s *Store) LookupWorkload(signature, device string) (WorkloadStats, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var totalExec time.Duration
	var minExec, maxExec time.Duration
	var totalRuns, successRuns int
	var lastAt time.Time

	for _, r := range s.data.Runs {
		if r.Signature != signature || r.SelectedDevice != device {
			continue
		}
		totalRuns++
		if r.Timestamp.After(lastAt) {
			lastAt = r.Timestamp
		}
		if r.Success && r.ExecDuration > 0 {
			successRuns++
			totalExec += r.ExecDuration
			if minExec == 0 || r.ExecDuration < minExec {
				minExec = r.ExecDuration
			}
			if r.ExecDuration > maxExec {
				maxExec = r.ExecDuration
			}
		}
	}
	if successRuns == 0 {
		return WorkloadStats{}, false
	}
	return WorkloadStats{
		Signature:   signature,
		Device:      device,
		Samples:     successRuns,
		SuccessRate: float64(successRuns) / float64(totalRuns),
		AvgExec:     totalExec / time.Duration(successRuns),
		MinExec:     minExec,
		MaxExec:     maxExec,
		LastRunAt:   lastAt,
	}, true
}

// RecentRuns returns up to limit most recent runs (newest first).
func (s *Store) RecentRuns(limit int) []RunRecord {
	s.mu.Lock()
	defer s.mu.Unlock()

	n := len(s.data.Runs)
	if limit <= 0 || limit > n {
		limit = n
	}
	out := make([]RunRecord, 0, limit)
	for i := n - 1; i >= n-limit; i-- {
		out = append(out, s.data.Runs[i])
	}
	return out
}

// Summary aggregates overall run counts and per-device statistics.
type Summary struct {
	TotalRuns      int                        `json:"total_runs"`
	LocalRuns      int                        `json:"local_runs"`
	RemoteRuns     int                        `json:"remote_runs"`
	SuccessRuns    int                        `json:"success_runs"`
	FallbackRuns   int                        `json:"fallback_runs"`
	TotalExecTime  time.Duration              `json:"total_exec_time"`
	TotalXferTime  time.Duration              `json:"total_transfer_time"`
	Benchmarks     map[string]DeviceBenchmark `json:"benchmarks"`
	DeviceRunCount map[string]int             `json:"device_run_count"`
	Recent         []RunRecord                `json:"recent_runs"`
}

// Summarize computes aggregate statistics across recorded runs.
func (s *Store) Summarize(recentLimit int) Summary {
	s.mu.Lock()
	defer s.mu.Unlock()

	sum := Summary{
		Benchmarks:     make(map[string]DeviceBenchmark, len(s.data.Benchmarks)),
		DeviceRunCount: make(map[string]int),
	}
	for k, v := range s.data.Benchmarks {
		sum.Benchmarks[k] = v
	}
	for _, r := range s.data.Runs {
		sum.TotalRuns++
		if r.IsLocal {
			sum.LocalRuns++
		} else {
			sum.RemoteRuns++
		}
		if r.Success {
			sum.SuccessRuns++
		}
		if r.FallbackUsed {
			sum.FallbackRuns++
		}
		sum.TotalExecTime += r.ExecDuration
		sum.TotalXferTime += r.TransferDuration
		sum.DeviceRunCount[r.SelectedDevice]++
	}

	n := len(s.data.Runs)
	if recentLimit <= 0 || recentLimit > n {
		recentLimit = n
	}
	sum.Recent = make([]RunRecord, 0, recentLimit)
	for i := n - 1; i >= n-recentLimit; i-- {
		sum.Recent = append(sum.Recent, s.data.Runs[i])
	}
	sort.Slice(sum.Recent, func(i, j int) bool {
		return sum.Recent[i].Timestamp.After(sum.Recent[j].Timestamp)
	})
	return sum
}

func (s *Store) saveLocked() error {
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return fmt.Errorf("create stats dir %s: %w", dir, err)
	}
	raw, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal stats: %w", err)
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0600); err != nil {
		return fmt.Errorf("write temp stats %s: %w", tmp, err)
	}
	if err := os.Rename(tmp, s.path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("replace stats %s: %w", s.path, err)
	}
	return nil
}
