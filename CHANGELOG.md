# Changelog

## v0.1.0 (Initial Release Candidate)

### Implemented
- **Core CLI (`cmd/microcompute`, `internal/cli`)**: `init`, `device add/remove`, `devices`, `doctor`, `benchmark`, `plan`, `run`, `stats`, and `version` with `--json` support.
- **Hardware & Network Profiling (`internal/profiler`, `internal/network`)**: Cross-platform local profiling via `gopsutil/v4`, batched remote SSH profiling (CPU cores, load, RAM, NVIDIA GPU), SSH RTT measurement, SFTP upload/download throughput benchmarking, and optional `tailscale status --json` peer discovery.
- **Cost-Based Placement Scheduler (`internal/scheduler`)**: Models connection overhead, input transfer, queue delay, execution time, and output transfer with anti-thrashing hysteresis (`min_speedup_ratio`, `min_benefit`), RAM/GPU hard filters, and explicit cold-start vs historical confidence tracking.
- **Pure-Go Transfer & Execution (`internal/transfer`, `internal/exec`, `internal/orchestrator`)**: Validated SFTP input staging and atomic output retrieval inside isolated per-job directories, sensitive-path guardrails, shell-safe remote quoting, direct-argv local execution, pre-execution safe fallback, and persistent run history (`internal/history`).
- **Verification**: Unit tests across all internal packages plus real localhost SSH + SFTP + `known_hosts` end-to-end integration tests.
