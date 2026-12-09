# MicroCompute Architecture

## 1. Design Philosophy

MicroCompute is built as a single-binary Go CLI that reuses proven primitives rather than reinventing SSH or OS-level metrics collection:

- **`pkg/sshutil`** & **`internal/errors`** & **`internal/util`** (adapted from [`rileyhilliard/rr`](https://github.com/rileyhilliard/rr), MIT): Native Go SSH dialing (`golang.org/x/crypto/ssh`), `knownhosts` host-key verification, `~/.ssh/config` resolution (`ProxyJump`, `ProxyCommand`, `IdentityFile`), `ssh-agent` integration, structured error codes, and POSIX shell quoting.
- **`github.com/shirou/gopsutil/v4`** (BSD-3-Clause): Cross-platform local CPU, memory, and load profiling on Windows, Linux, and macOS without CGO.
- **`github.com/pkg/sftp`** (BSD-2-Clause): Pure-Go SFTP file staging, output retrieval, and network throughput benchmarking over SSH without requiring an external `rsync` binary.

## 2. Package Layout

```text
cmd/microcompute/main.go   Binary entrypoint & build metadata
internal/
  cli/                     Cobra commands (init, device, devices, doctor, benchmark, plan, run, stats)
  config/                  Global (~/.microcompute/config.yaml) and project (.microcompute.yaml) config & validation
  doctor/                  Diagnostic checks (config, local profiler, known_hosts, optional tailscale, device SFTP)
  errors/                  Structured error codes (CONFIG, SSH, TRANSFER, EXEC, SECURITY, VALIDATION)
  exec/                    Direct argv local execution & isolated per-job remote SSH execution
  history/                 Persistent JSON execution history & benchmark cache (~/.microcompute/stats.json)
  network/                 SSH RTT latency, SFTP throughput benchmark, optional Tailscale peer discovery
  orchestrator/            End-to-end 12-step coordinator, pre-exec safe fallback, and benchmark runner
  profiler/                Local (gopsutil + nvidia-smi) and remote (batched SSH probe) hardware profiling
  scheduler/               Pure, independently testable cost-based workload placement policy
  transfer/                Validated SFTP input staging & atomic output retrieval
  util/                    Path traversal guard, sensitive-file detection, secret redaction, shell quoting
pkg/
  sshutil/                 SSH client, known_hosts verification, ssh_config parser, and mock testing utilities
```

## 3. Placement Cost Model

Unlike round-robin remote runners, `internal/scheduler` evaluates:

```text
RemoteTotal = ConnectOverhead
            + InputTransferTime
            + QueueDelay
            + EstimatedExecTime
            + OutputTransferTime
```

and compares it against `LocalTotal = EstimatedLocalExecTime`:

1. **Hard eligibility filters**: unreachable device, busy/locked, insufficient available RAM (`RequiredRAMMB`), or missing required GPU (`RequiresGPU`).
2. **Honest unknown handling**: missing CPU/RAM/bandwidth/historical metrics are tagged with `EstimateConfidence` (`measured`, `hybrid`, `cold-start`, or `unknown`) rather than fabricated.
3. **Anti-thrashing hysteresis**: offloading only occurs when both:
   - `LocalTotal - RemoteTotal >= defaults.min_benefit` (default `500ms`), and
   - `LocalTotal / RemoteTotal >= defaults.min_speedup_ratio` (default `1.15`).

## 4. Execution Lifecycle (`microcompute run`)

1. Validate command, `--input` paths, and `--output` paths against workspace root (no traversal, sensitive-path consent check).
2. Probe local device and configured remote devices concurrently.
3. Compute `PlacementPlan` via `scheduler.Decide`.
4. If local wins (or `--local`): execute directly via `exec.CommandContext` (no shell wrapper).
5. If remote wins: open SFTP session, create isolated `mc-<pid>-<ns>` job directory, upload **only** declared inputs.
6. Run quoted `argv` inside the isolated remote job directory while streaming stdout/stderr live.
7. If a failure occurs **before** remote execution starts (`connect` or `stage`), safely fall back to local when `local_fallback` is enabled. Once remote execution starts, never silently re-run locally.
8. Retrieve declared `--output` paths atomically, clean up the remote job directory, preserve exit code, and record run telemetry.
