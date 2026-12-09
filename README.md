# MicroCompute

**Your devices. One compute pool.**

[![CI](https://github.com/WillcolsonRx/microcompute/actions/workflows/ci.yml/badge.svg)](https://github.com/WillcolsonRx/microcompute/actions/workflows/ci.yml)
[![Go](https://img.shields.io/github/go-mod/go-version/WillcolsonRx/microcompute)](go.mod)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

Borrow computing power from your own devices. MicroCompute intelligently decides where your workload should run.

MicroCompute is a single-binary, agentless Go CLI that lets you pool CPU, RAM, and GPU capacity across your own trusted machines over standard SSH and SFTP — without Docker, Kubernetes, databases, or background daemons.

---

## Why MicroCompute?

Most remote execution tools (`ssh`, `rsync && ssh`, GNU Parallel, `rr`) answer *"Which remote machine is free?"* MicroCompute answers:

> *"Where can this particular workload finish most effectively, including the cost of moving it?"*

Before offloading a command, MicroCompute profiles local and remote hardware, checks memory/GPU requirements and network characteristics, and evaluates:

```text
Remote completion = Connect overhead + Input transfer + Queue delay + Estimated exec + Output transfer
```

If network transfer or SSH startup overhead outweighs the compute speedup — or falls below your configured benefit thresholds — MicroCompute keeps the job **local**.

### Why Existing Alternatives Fall Short

| Tool | Limitation for Personal Compute Pooling |
| --- | --- |
| `rsync && ssh` | Always runs remotely; no cost model, no hardware profiling, no local/remote comparison |
| GNU Parallel | GPLv3 Perl script; distributes across a host list without transfer-aware placement |
| `Overv/outrun` | Python + Linux-only FUSE/chroot; often needs elevated privileges |
| `rileyhilliard/rr` | Built for syncing entire codebases to test runners via `rsync` + `/bin/sh` (requires WSL on Windows); no placement cost model |
| Kubernetes / BOINC | Heavyweight clusters, daemons, or volunteer servers — overkill for a laptop + desktop + Mac mini |

---

## Quick Start

### Install

**Go Install (requires Go 1.25+):**

```bash
go install github.com/WillcolsonRx/microcompute/cmd/microcompute@latest
```

**Prebuilt Binaries:** Download from [GitHub Releases](https://github.com/WillcolsonRx/microcompute/releases) (generated via GoReleaser when tagged).

**Build from Source:**

```bash
git clone https://github.com/WillcolsonRx/microcompute.git
cd microcompute
go build -ldflags="-s -w" -o microcompute ./cmd/microcompute
```

### Usage

```bash
# 1. Initialize ~/.microcompute/config.yaml
microcompute init

# 2. Register a trusted remote machine over SSH
microcompute device add desktop user@desktop

# 3. Inspect live hardware & connectivity across your pool
microcompute devices
microcompute doctor

# 4. Benchmark CPU, SSH latency, and SFTP upload/download throughput
microcompute benchmark

# 5. Dry-run placement (no remote side effects)
microcompute plan --input video.mp4 --output result.mp4 -- ffmpeg -i video.mp4 result.mp4

# 6. Execute with intelligent placement, declared I/O staging, and live output
microcompute run --input video.mp4 --output result.mp4 --explain -- ffmpeg -i video.mp4 result.mp4

# Force local or pin a specific device
microcompute run --local -- python script.py
microcompute run --device desktop -- make build

# Inspect execution history & savings
microcompute stats
```

### Project Presets (`.microcompute.yaml`) & Shell Completions

Commit a `.microcompute.yaml` (see [examples/project.example.yaml](examples/project.example.yaml)) to define reusable presets and device allowlists, then run by preset name:

```bash
microcompute plan transcode
microcompute run --explain transcode
```

Generate shell autocompletion scripts (`bash`, `zsh`, `fish`, `powershell`):

```bash
microcompute completion bash > /etc/bash_completion.d/microcompute
```

Add `--json` to any command for machine-readable output (ideal for AI coding agents and automation scripts).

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

See [ARCHITECTURE.md](ARCHITECTURE.md) for package boundaries and cost-model details.

---

## Measured Benchmarks (Loopback & Windows Local)

- **Stripped binary size (`windows/amd64`):** 7,574,528 bytes (~7.22 MB)
- **Active memory (`microcompute benchmark`):** 8.64 MB working set
- **Warm CLI startup:** 24.4 – 56.3 ms (median 27.8 ms)
- **Placement scheduler overhead (`BenchmarkDecide-8`):** 3.38 µs/op
- **Local hardware profiler (`BenchmarkLocalProfiler-8`):** 164.0 ms/op

Full measurements and methodology: [BENCHMARKS.md](BENCHMARKS.md).

---

## Verified Platforms

- **Executed & verified:** `windows/amd64` (unit tests, CLI, and localhost SSH+SFTP integration suite).
- **Cross-compiled (untested on target hosts):** `linux/amd64`, `darwin/arm64` (automated CI runs on Ubuntu, macOS, and Windows in [`.github/workflows/ci.yml`](.github/workflows/ci.yml)).

---

## Security Model

- Enforces OpenSSH `known_hosts` host-key verification by default (no silent `InsecureIgnoreHostKey`).
- Rejects path traversal (`..`, symlink escapes) on both `--input` and `--output` paths.
- Blocks sensitive files (`.ssh`, `.aws`, `.gnupg`, `.kube`, `.env*`, private keys) unless `--allow-sensitive` is explicitly passed.
- Stages only declared inputs into an isolated per-job remote directory and cleans it up afterward.
- Quotes every remote argument via `ShellQuote`; executes local commands directly without a shell.
- Falls back to local **only** on pre-execution failures (`connect` / `stage`); never blindly re-runs a command locally after remote execution has started.

See [SECURITY.md](SECURITY.md) for the full threat model.

---

## Honest Limitations

- Designed for **trusted personal devices** over SSH/SFTP, not untrusted multi-tenant sandboxing.
- Remote hardware probing currently uses POSIX shell commands (Linux/macOS remotes); Windows remotes running OpenSSH without a POSIX shell are not probed automatically yet.
- Multi-machine physical LAN/WAN benchmarks were not run in this environment; remote execution was verified against an in-process SSH + SFTP server over `127.0.0.1`.
- Optional `tailscale` discovery relies on `tailscale status --json` when installed and was unit-tested with captured JSON fixtures rather than a live tailnet.
- `go test -race` requires CGO/`gcc`, which was unavailable on the local Windows build host (configured in Linux/macOS CI).

---

## Roadmap

- **Implemented (P0 + P1):** Device registration, SSH/SFTP execution, local/remote CPU/RAM/GPU profiling, cost-based placement with hysteresis, declared I/O staging/retrieval, `plan` dry-run, safe pre-exec fallback, `doctor`, `benchmark`, `stats`, `--json` output, and optional Tailscale peer discovery/transport classification.
- **Planned (P2):** Peer-to-peer content-addressed result caching, WASM execution capsules, battery/thermal-aware scheduling, Wake-on-LAN integration, and SDK/MCP bindings.

---

## Upstream Acknowledgements

MicroCompute builds on and preserves attribution for:
- [`rileyhilliard/rr`](https://github.com/rileyhilliard/rr) (MIT) — native Go SSH client, `known_hosts` verification, `ssh_config` resolution, error formatting, and shell quoting.
- [`shirou/gopsutil`](https://github.com/shirou/gopsutil) (BSD-3-Clause) — cross-platform local hardware profiling.
- [`pkg/sftp`](https://github.com/pkg/sftp) (BSD-2-Clause) — pure-Go SFTP transport.

See [LICENSE](LICENSE) and [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
