<div align="center">

# MicroCompute

**Your devices. One compute pool.**

Borrow computing power from your own devices. MicroCompute intelligently decides where your workload should run.

[![CI](https://github.com/WillcolsonRx/microcompute/actions/workflows/ci.yml/badge.svg)](https://github.com/WillcolsonRx/microcompute/actions/workflows/ci.yml)
[![Go](https://img.shields.io/github/go-mod/go-version/WillcolsonRx/microcompute)](go.mod)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

</div>

---

MicroCompute is a single-binary (~7.2 MB), agentless Go CLI that pools CPU, RAM, and GPU capacity across your own trusted machines over standard SSH and SFTP — **without Docker, Kubernetes, databases, or remote background daemons**.

<p align="center">
  <img src="assets/demo.svg" alt="MicroCompute placement demo: offloading when faster, staying local when transfer overhead dominates" width="880"/>
</p>

## Contents

- [Why MicroCompute?](#why-microcompute)
- [Quick Start](#quick-start)
- [Configuration & Presets](#configuration--presets)
- [CLI Reference](#cli-reference)
- [Architecture](#architecture)
- [Measured Benchmarks](#measured-benchmarks)
- [Security Model](#security-model)
- [Troubleshooting](#troubleshooting)
- [Verified Platforms & Honest Limitations](#verified-platforms--honest-limitations)
- [Roadmap & Upstream Acknowledgements](#roadmap--upstream-acknowledgements)

---

## Why MicroCompute?

Most remote execution tools (`ssh`, `rsync && ssh`, GNU Parallel, `rr`) answer *"Which remote machine is free?"* MicroCompute answers:

> *"Where can this particular workload finish most effectively, including the cost of moving it?"*

Before running a command, MicroCompute probes local and remote devices, checks memory/GPU constraints and network conditions, and compares total completion time:

```text
Remote total = Connect overhead + Input transfer + Queue delay + Estimated exec + Output transfer
```

If moving the inputs and outputs takes longer than running locally—or fails your configured speedup/benefit thresholds (`min_speedup_ratio: 1.15`, `min_benefit: 500ms`)—MicroCompute keeps the job **local** and explains why.

### How It Compares

| Tool | Cost-Aware Placement | Declared I/O Staging | Zero Remote Daemon | Native Windows + Unix |
| --- | :---: | :---: | :---: | :---: |
| **MicroCompute** | **Yes** | **Yes (SFTP)** | **Yes** | **Yes** |
| `rsync && ssh` | No | Manual | Yes | Needs `rsync` (WSL) |
| `rileyhilliard/rr` | No (first free host) | Whole tree sync | Yes | WSL required |
| GNU Parallel (GPLv3) | No | Partial | Yes | Needs Perl + SSH |
| `Overv/outrun` | No | FUSE proxy | No (FUSE/chroot) | Linux only |
| Kubernetes / BOINC | Cluster / grid | Volume / workunit | No | Heavyweight |

---

## Quick Start

### 1. Install

**Via `go install` (requires Go 1.26+):**

```bash
go install github.com/WillcolsonRx/microcompute/cmd/microcompute@latest
```

**Build from source:**

```bash
git clone https://github.com/WillcolsonRx/microcompute.git
cd microcompute
go build -ldflags="-s -w" -o microcompute ./cmd/microcompute
```

**Windows GUI Setup Installer:** Download `microcompute-setup-amd64.exe` (or `arm64`) from [GitHub Releases](https://github.com/WillcolsonRx/microcompute/releases) — includes a native dark-mode setup wizard, automatic `PATH` configuration, optional SSH/Tailscale auto-discovery, Start Menu shortcut, PowerShell completion, and Windows *Apps & Features* uninstaller (`--silent` also supported).

**Prebuilt archives (Linux / macOS / Windows):** Download `.tar.gz` / `.zip` archives from [GitHub Releases](https://github.com/WillcolsonRx/microcompute/releases).

### 2. Initialize & Register Devices

```bash
# Create ~/.microcompute/config.yaml and scan ~/.ssh/config + Tailscale peers
microcompute init

# Or auto-register discovered SSH/Tailscale hosts right away
microcompute init --auto-add

# Or add a device manually
microcompute device add desktop user@desktop
```

### 3. Inspect, Benchmark, Plan, and Run

```bash
# Check hardware capabilities & connectivity across your pool
microcompute devices
microcompute doctor

# Measure local CPU score, SSH RTT, and SFTP upload/download throughput
microcompute benchmark

# Dry-run placement without modifying remote state
microcompute plan --input video.mp4 --output result.mp4 -- ffmpeg -i video.mp4 result.mp4

# Execute with automatic placement, SFTP staging/retrieval, and explanation
microcompute run --input video.mp4 --output result.mp4 --explain -- ffmpeg -i video.mp4 result.mp4

# Force local execution or pin a specific remote device
microcompute run --local -- python script.py
microcompute run --device desktop -- make build

# Review execution history and transfer/compute breakdown
microcompute stats
```

---

## Configuration & Presets

### Global Config (`~/.microcompute/config.yaml`)

```yaml
version: 1
defaults:
  probe_timeout: 3s
  exec_timeout: 30m
  local_fallback: on-pre-exec-failure   # never | on-pre-exec-failure | always
  min_speedup_ratio: 1.15
  min_benefit: 500ms
  allow_sensitive_inputs: false
  tailscale_discovery: true
devices:
  desktop:
    ssh:
      - user@192.168.1.50              # LAN tried first
      - user@desktop.tailnet.ts.net    # Tailscale fallback
    work_dir: /tmp/microcompute-jobs
    tags: [gpu, x86_64]
    cost_weight: 1.0
```

See [examples/config.example.yaml](examples/config.example.yaml). Override locations with `MICROCOMPUTE_HOME` or `MICROCOMPUTE_CONFIG`.

### Project Presets (`.microcompute.yaml`)

Commit a `.microcompute.yaml` (see [examples/project.example.yaml](examples/project.example.yaml)) in a repository to define repeatable workloads and device allowlists:

```yaml
version: 1
devices: [desktop]
workloads:
  transcode:
    command: ffmpeg -i input.mp4 output.mp4
    inputs: [input.mp4]
    outputs: [output.mp4]
    min_ram_gb: 2
```

Then run by preset name:

```bash
microcompute plan transcode
microcompute run --explain transcode
```

---

## CLI Reference

| Command | Purpose |
| --- | --- |
| `microcompute init [--auto-add] [--no-discover]` | Initialize config and scan `~/.ssh/config` & Tailscale peers |
| `microcompute device add <name> <user@host>` | Register a remote device (or `--local`) |
| `microcompute device remove <name>` | Remove a registered device |
| `microcompute devices` | Probe and display local + remote CPU, free RAM, GPU, and RTT |
| `microcompute doctor` | Diagnose config, `known_hosts`, local profiler, SSH, and SFTP |
| `microcompute benchmark [--device name]` | Measure CPU ops/s, SSH latency, and SFTP throughput |
| `microcompute plan [flags] -- <cmd...>` | Dry-run cost model and placement explanation |
| `microcompute run [flags] -- <cmd...>` | Stage declared inputs, execute on chosen device, retrieve outputs |
| `microcompute stats [--limit N]` | Show execution history, fallbacks, and stored benchmarks |
| `microcompute completion [bash\|zsh\|fish\|powershell]` | Generate shell autocompletion scripts |

> **AI Agents & Scripting:** Pass `--json` to any command (`plan`, `run`, `devices`, `doctor`, `benchmark`, `stats`) for structured JSON output. In `run --json`, child stdout/stderr stream to `stderr` so `stdout` stays valid JSON.

---

## Architecture

```mermaid
flowchart LR
    CLI["CLI (plan / run / benchmark / doctor)"] --> Val["Path & Sensitive-File Guard"]
    Val --> Probe["Local (gopsutil) & Remote (SSH) Profilers"]
    Probe --> Hist["History & Benchmark Store"]
    Hist --> Sched["Cost-Based Placement Scheduler"]
    Sched -->|Local wins| LocalExec["Direct argv Exec (os/exec)"]
    Sched -->|Remote wins| SFTP["SFTP Stage Declared Inputs"]
    SFTP --> RemoteExec["Isolated Remote Job Dir Exec (SSH)"]
    RemoteExec --> Pull["Atomic SFTP Output Retrieval + Cleanup"]
    LocalExec --> Hist
    Pull --> Hist
```

Deep dive into packages, cost formulas, and trust boundaries: [ARCHITECTURE.md](ARCHITECTURE.md).

---

## Measured Benchmarks

Observed on `11th Gen Intel Core i5-1155G7 @ 2.50GHz` (`windows/amd64`, `go1.27.4`, `CGO_ENABLED=0`) and an in-process localhost SSH+SFTP test endpoint:

| Metric | Observed Measurement |
| --- | --- |
| Stripped binary size (`windows/amd64`) | **7,574,528 bytes (~7.22 MB)** (`linux/amd64`: 6.84 MB, `darwin/arm64`: 6.54 MB) |
| Active / peak working set (`benchmark`) | **8.64 MB** |
| Warm CLI startup (`version`, 5 runs) | **24.4 – 56.3 ms** (median **27.8 ms**) |
| Placement scheduler (`BenchmarkDecide-8`) | **3,380 ns/op** (`1,224 B/op`, `21 allocs/op`) |
| Local hardware profiler (`BenchmarkLocalProfiler-8`) | **164.0 ms/op** (reduced from 388.7 ms via concurrent sub-probes) |
| Loopback SSH+SFTP 1 MiB round-trip | **324.3 ms/op** (~6.2 MB/s bidirectional encrypted loopback) |

Full methodology and placement proof scenarios: [BENCHMARKS.md](BENCHMARKS.md).

---

## Security Model

- **Strict SSH host-key verification:** Uses OpenSSH `~/.ssh/known_hosts` by default (rejects unknown or mismatched host keys).
- **Path confinement:** Rejects `..` traversal, NUL bytes, and symlink escapes on all `--input` and `--output` paths; writes retrieved outputs atomically.
- **Sensitive-file guard:** Blocks `.ssh`, `.aws`, `.gnupg`, `.kube`, `.git`, `.env*`, and private key extensions unless `--allow-sensitive` is explicitly passed.
- **Shell-injection resistance:** Remote arguments are individually quoted with `ShellQuote` inside an isolated temporary job directory; local commands invoke `os/exec` directly without a shell.
- **Safe fallback semantics:** Falls back to local **only** on pre-execution failures (`connect` / `stage`). Once remote execution starts, MicroCompute never silently re-runs locally to avoid duplicate side effects.

See [SECURITY.md](SECURITY.md) for the complete threat model.

---

## Troubleshooting

- **`knownhosts: key is unknown` / host-key mismatch:** MicroCompute never disables host-key verification automatically. Connect once manually (`ssh user@host`) or run `ssh-keyscan <host> >> ~/.ssh/known_hosts` to record the trusted key, then re-run `microcompute doctor`.
- **`Couldn't start SFTP subsystem`:** Verify `Subsystem sftp` is enabled in the remote host's `/etc/ssh/sshd_config` and the remote user can write to `work_dir` (default `/tmp/microcompute-jobs`).
- **`refusing to transfer sensitive path`:** By design, credential files like `.env` or `*.pem` are blocked from remote staging. Pass `--allow-sensitive` only if you intentionally want to upload that file to your trusted remote host.
- **Workloads stay local unexpectedly:** Run `microcompute benchmark` first so the scheduler uses measured SFTP bandwidth and CPU scores instead of conservative cold-start estimates, or inspect the cost breakdown with `microcompute plan --explain -- <cmd>`.

---

## Verified Platforms & Honest Limitations

- **Executed & verified:** `windows/amd64` (unit tests, CLI workflows, and real localhost SSH+SFTP+`known_hosts` end-to-end integration tests).
- **Cross-compiled only:** `linux/amd64` and `darwin/arm64` binaries built cleanly; Linux/macOS runtime + `go test -race` are configured in [CI](.github/workflows/ci.yml).
- **Current scope limits:**
  - Remote hardware probing uses POSIX shell commands (Linux/macOS remotes); Windows SSH remotes without a POSIX shell are not probed automatically yet.
  - Multi-machine physical LAN/Tailscale benchmarks have not yet been recorded on separate physical hosts (remote integration tests ran over `127.0.0.1` loopback).
  - Tailscale discovery (`tailscale status --json`) was tested via fixture parsing rather than a live tailnet.

---

## Roadmap & Upstream Acknowledgements

- **Implemented (P0 + P1):** Device registration & SSH/Tailscale discovery, SSH/SFTP execution, local/remote CPU/RAM/GPU profiling, cost-based placement with hysteresis, declared I/O staging/retrieval, `plan` dry-run, `.microcompute.yaml` presets, safe pre-exec fallback, `doctor`, `benchmark`, `stats`, shell completions, and `--json` output.
- **Planned (P2):** Content-addressed result caching, WASM execution capsules, battery/thermal-aware scheduling, Wake-on-LAN integration, and SDK/MCP bindings.

MicroCompute preserves attribution for its upstream foundations:
- [`rileyhilliard/rr`](https://github.com/rileyhilliard/rr) (MIT, Copyright (c) 2025 Riley Hilliard) — native Go SSH client, `known_hosts` verification, `ssh_config` resolution, error formatting, and shell quoting.
- [`shirou/gopsutil`](https://github.com/shirou/gopsutil) (BSD-3-Clause) — cross-platform local hardware profiling.
- [`pkg/sftp`](https://github.com/pkg/sftp) (BSD-2-Clause) — pure-Go SFTP transport.

See [LICENSE](LICENSE), [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md), and [CONTRIBUTING.md](CONTRIBUTING.md).
