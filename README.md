<div align="center">

<img src="assets/hero.svg" alt="MicroCompute - Your devices. One compute pool." width="920"/>

<br/><br/>

[![CI](https://img.shields.io/github/actions/workflow/status/WillcolsonRx/microcompute/ci.yml?branch=main&style=for-the-badge&logo=githubactions&logoColor=white&label=CI)](https://github.com/WillcolsonRx/microcompute/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/WillcolsonRx/microcompute?style=for-the-badge&color=34d399&logo=github)](https://github.com/WillcolsonRx/microcompute/releases/latest)
[![Go](https://img.shields.io/github/go-mod/go-version/WillcolsonRx/microcompute?style=for-the-badge&logo=go&logoColor=white&color=38bdf8)](go.mod)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg?style=for-the-badge)](LICENSE)

<h1>MicroCompute</h1>
<h3>Run jobs on your faster machine, but only when the transfer is worth it.</h3>

<p>
  <a href="https://github.com/WillcolsonRx/microcompute/releases/latest">Download</a> &bull;
  <a href="#try-it-without-ssh">Try the demo first</a> &bull;
  <a href="#30-second-demo">Watch the demo</a> &bull;
  <a href="#quick-start">Quick Start</a> &bull;
  <a href="#real-world-use-cases">Use Cases</a> &bull;
  <a href="#windows-gui-setup-wizard">Windows Installer</a> &bull;
  <a href="#cli-reference">CLI Reference</a> &bull;
  <a href="#measured-benchmarks">Benchmarks</a> &bull;
  <a href="#security-model">Security</a> &bull;
  <a href="media/README.md">Media Kit</a>
</p>

</div>

---

**MicroCompute** is a Go CLI that decides whether a build, test suite, or video encode will finish sooner on your machine or on another computer you own. It compares local runtime with the full remote cost: connecting, uploading inputs, waiting in the queue, running the job, and downloading outputs. If staying local looks faster, it stays local and tells you why.

Install one binary on the machine you launch from. Remote machines need SSH/SFTP and the tools your job uses, but no MicroCompute daemon, Docker, or Kubernetes.

## Try it without SSH

With Go installed, run this from any directory:

```sh
go run github.com/WillcolsonRx/microcompute/cmd/microcompute@main demo
```

No clone, configuration, or second machine needed. The demo runs the scheduler with simulated inputs: a small transfer on a fast LAN picks the desktop; a large transfer on a slow link stays local. It does not execute a workload. This command uses the development branch; the current **v0.1.3** download does not include `demo`.

**Want real measurements?** On one Linux machine, 11 paired FFmpeg transcodes produced byte-identical output across all 22 runs. The median paired difference with MicroCompute was **+9.4 ms**, with substantial run-to-run variation. This measures local overhead, not remote speedup. [See the method and raw results](BENCHMARKS.md#real-job-ffmpeg-transcode-on-one-linux-cloud-machine).

<div align="center">
  <table>
    <tr>
      <td width="50%" valign="top">
        <h4>&#9889; Transfer-Cost-Aware Scheduler</h4>
        Models <code>Connect + Input Xfer + Queue + Exec + Output Xfer</code> against estimated local completion before deciding where to run.
      </td>
      <td width="50%" valign="top">
        <h4>&#128230; Declared I/O Only (Pure-Go SFTP)</h4>
        Stages only explicit <code>--input</code> files into isolated remote job directories, streams live output, and pulls <code>--output</code> files atomically.
      </td>
    </tr>
    <tr>
      <td width="50%" valign="top">
        <h4>&#128737; Zero Daemons, Strict SSH Trust</h4>
        Enforces <code>~/.ssh/known_hosts</code>, respects <code>~/.ssh/config</code> (<code>ProxyJump</code>, keys, agent), and blocks accidental secret uploads.
      </td>
      <td width="50%" valign="top">
        <h4>&#128187; Native Cross-Platform + Windows GUI</h4>
        Runs natively on Windows, Linux, and macOS (no WSL or <code>rsync</code> needed) and ships a dark-mode Windows GUI Setup Wizard.
      </td>
    </tr>
  </table>
</div>

---

## 30-Second Demo

Watch MicroCompute automatically **offload to `desktop`** when remote compute wins, and **stay `local`** when transfer overhead dominates (modeled after [examples/demo.ps1](examples/demo.ps1) and [examples/demo.sh](examples/demo.sh)):

<p align="center">
  <img src="assets/demo.gif" alt="MicroCompute chooses a faster desktop for one job and runs another locally when file transfers would erase the speedup" width="880"/>
</p>

**Try both outcomes.** From a source checkout, run `go test -v -run TestReproduciblePlacementScenarios ./internal/orchestrator`. The integration test checks that the scheduler offloads when the desktop wins and stays local when modeled transfer costs erase the speedup. These are controlled test scenarios, not physical-network benchmarks. See [the test setup and measurements](BENCHMARKS.md#placement-proof-scenarios-testreproducibleplacementscenarios).

Testing on two machines? [Open an issue](https://github.com/WillcolsonRx/microcompute/issues/new/choose) if a placement decision surprises you. Include the workload type, approximate input size, and a redacted `plan --explain` summary. Leave out hostnames, paths, and credentials.

---

## Quick Start

### 1. Install

**Windows GUI Setup Installer (Recommended on Windows):**

Download **`microcompute-setup-amd64.exe`** (or `arm64`) from [GitHub Releases](https://github.com/WillcolsonRx/microcompute/releases/latest) — includes a dark-mode Setup Wizard, automatic `PATH` configuration, optional SSH/Tailscale auto-discovery, Start Menu shortcut, PowerShell completion, and Windows *Apps & Features* uninstaller (`--silent` also supported).

**Via `go install` (requires Go 1.26+):**

```bash
go install github.com/WillcolsonRx/microcompute/cmd/microcompute@latest
```

**OS Packages & Package Managers:** See [packaging/README.md](packaging/README.md) for full details across every OS:

| OS | Available Packages & Manifests |
| --- | --- |
| **Windows (`amd64`, `arm64`)** | GUI Setup `.exe`, portable `.zip` ([Releases](https://github.com/WillcolsonRx/microcompute/releases/latest)), [Winget](packaging/winget/WillcolsonRx.MicroCompute/WillcolsonRx.MicroCompute.yaml), [Scoop](packaging/scoop/microcompute.json) |
| **Linux (`amd64`, `arm64`)** | `.deb` (Debian/Ubuntu), `.rpm` (Fedora/RHEL), `.apk` (Alpine) via GoReleaser `nfpms` + CI artifacts, `.tar.gz`, [Arch AUR `PKGBUILD`](packaging/aur/microcompute-bin/PKGBUILD), [Homebrew](packaging/homebrew/Formula/microcompute.rb) |
| **macOS (`amd64`, `arm64`)** | [Homebrew Formula](packaging/homebrew/Formula/microcompute.rb), Universal `.pkg` builder ([scripts/build-macos-pkg.sh](scripts/build-macos-pkg.sh)), `.tar.gz` |

**Build from source:**

```bash
git clone https://github.com/WillcolsonRx/microcompute.git
cd microcompute
go build -ldflags="-s -w" -o microcompute ./cmd/microcompute
```

### 2. Initialize & Register Devices

```bash
# Create ~/.microcompute/config.yaml and scan ~/.ssh/config + Tailscale peers
microcompute init

# Or auto-register discovered SSH/Tailscale hosts immediately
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
microcompute plan --input video.mp4 --output result.mp4 --explain -- ffmpeg -i video.mp4 result.mp4

# Execute with automatic placement, SFTP staging/retrieval, and explanation
microcompute run --input video.mp4 --output result.mp4 --explain -- ffmpeg -i video.mp4 result.mp4

# Force local execution or pin a specific remote device
microcompute run --local -- python script.py
microcompute run --device desktop -- make build

# Review execution history and transfer/compute breakdown
microcompute stats
```

---

## Why MicroCompute?

Most remote execution tools (`ssh`, `rsync && ssh`, GNU Parallel, `rr`) answer *"Which remote machine is free?"* MicroCompute answers:

> *"Where can this particular workload finish most effectively, including the cost of moving it?"*

<p align="center">
  <img src="assets/architecture.svg" alt="MicroCompute animated placement and execution pipeline" width="900"/>
</p>

If moving declared inputs and outputs takes longer than running locally—or fails your configured speedup/benefit thresholds (`min_speedup_ratio: 1.15`, `min_benefit: 500ms`)—MicroCompute keeps the job **local** and explains why.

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

## Real-World Use Cases

- **Laptop + Desktop Pair:** Compile heavy codebases, run test suites, or transcode media with FFmpeg from a quiet laptop by offloading to an idle desktop workstation over LAN or Tailscale.
- **Homelab / Mini-PC Compute Pool:** Share bursty CPU and GPU workloads across 2–5 personal machines without deploying Kubernetes, Nomad, or container registries.
- **Automatic Anti-Slowdown Guard:** Prevent slow hotel/tethered Wi-Fi connections from hurting productivity—when SFTP upload/download exceeds compute savings, `microcompute run` automatically chooses local execution.
- **Scriptable & AI-Agent Tooling (`--json`):** Call `microcompute --json plan` or `microcompute --json run` from editors, CI scripts, or local automation agents with clean JSON output on `stdout`.

---

## Windows GUI Setup Wizard

Built in pure Go (`cmd/microcompute-setup`) with GDI+ double-buffered rendering, per-monitor DPI scaling, and embedded CLI payload (~10 MB total):

<p align="center">
  <img src="assets/installer-preview.png" alt="MicroCompute Windows GUI Setup Wizard screens: Welcome, Options, Installing, Ready" width="880"/>
</p>

<details>
<summary><b>Silent install / uninstall &amp; local installer build instructions</b></summary>

```powershell
# Silent per-user install (no UAC needed)
.\microcompute-setup-amd64.exe --silent

# Silent uninstall
.\microcompute-setup-amd64.exe --uninstall --silent

# Build the Windows GUI setup binary locally from source
.\scripts\build-installer.ps1 -Version 0.1.2 -Arch amd64
```

</details>

---

## Configuration & Presets

<details open>
<summary><b>Global Config (<code>~/.microcompute/config.yaml</code>)</b></summary>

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

</details>

<details>
<summary><b>Project Presets (<code>.microcompute.yaml</code>) &amp; Shell Completions</b></summary>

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

Generate shell autocompletion scripts (`bash`, `zsh`, `fish`, `powershell`):

```bash
microcompute completion bash > /etc/bash_completion.d/microcompute
```

</details>

<details>
<summary><b>Machine-Readable Output (<code>--json</code>) for AI Agents &amp; Scripts</b></summary>

Pass `--json` to any command (`plan`, `run`, `devices`, `doctor`, `benchmark`, `stats`). In `run --json`, child stdout/stderr stream to `stderr` so `stdout` stays valid JSON:

```bash
microcompute --json plan -- echo hello
```

</details>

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

---

## Measured Benchmarks

**Real FFmpeg job on one Linux cloud machine:** direct FFmpeg median **2,323.1 ms** vs. **2,351.5 ms** through MicroCompute (11 timed pairs, byte-identical outputs). This measures local overhead, not remote speedup. [Method and raw data](BENCHMARKS.md#real-job-ffmpeg-transcode-on-one-linux-cloud-machine).

Observed on `11th Gen Intel Core i5-1155G7 @ 2.50GHz` (`windows/amd64`, `go1.27.4`, `CGO_ENABLED=0`) and an in-process localhost SSH+SFTP test endpoint:

| Metric | Observed Measurement |
| --- | --- |
| Stripped CLI binary size (`windows/amd64`) | **7,574,528 bytes (~7.22 MB)** (`linux/amd64`: 6.84 MB, `darwin/arm64`: 6.54 MB) |
| Active / peak working set (`benchmark`) | **8.64 MB** |
| Warm CLI startup (`version`, 5 runs) | **24.4 – 56.3 ms** (median **27.8 ms**) |
| Placement scheduler (`BenchmarkDecide-8`) | **3,380 ns/op** (`1,224 B/op`, `21 allocs/op`) |
| Local hardware profiler (`BenchmarkLocalProfiler-8`) | **164.0 ms/op** (reduced from 388.7 ms via concurrent sub-probes) |
| Loopback SSH+SFTP 1 MiB round-trip | **324.3 ms/op** (~6.2 MB/s bidirectional encrypted loopback) |

Full methodology, architecture details, and placement proof scenarios: [ARCHITECTURE.md](ARCHITECTURE.md) &bull; [BENCHMARKS.md](BENCHMARKS.md).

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

<details>
<summary><b>Common setup &amp; SSH diagnostics</b></summary>

- **`knownhosts: key is unknown` / host-key mismatch:** MicroCompute never disables host-key verification automatically. Connect once manually (`ssh user@host`) or run `ssh-keyscan <host> >> ~/.ssh/known_hosts` to record the trusted key, then re-run `microcompute doctor`.
- **`Couldn't start SFTP subsystem`:** Verify `Subsystem sftp` is enabled in the remote host's `/etc/ssh/sshd_config` and the remote user can write to `work_dir` (default `/tmp/microcompute-jobs`).
- **`refusing to transfer sensitive path`:** By design, credential files like `.env` or `*.pem` are blocked from remote staging. Pass `--allow-sensitive` only if you intentionally want to upload that file to your trusted remote host.
- **Workloads stay local unexpectedly:** Run `microcompute benchmark` first so the scheduler uses measured SFTP bandwidth and CPU scores instead of conservative cold-start estimates, or inspect the cost breakdown with `microcompute plan --explain -- <cmd>`.

</details>

---

## Verified Platforms & Honest Limitations

- **Executed & verified:** `windows/amd64` (unit tests, CLI workflows, Windows GUI installer preview/core tests, and real localhost SSH+SFTP+`known_hosts` end-to-end integration tests) plus automated CI across `ubuntu-latest`, `macos-latest` (including `go test -race`), and `windows-latest`.
- **Current scope limits:**
  - Remote hardware probing uses POSIX shell commands (Linux/macOS remotes); Windows SSH remotes without a POSIX shell are not probed automatically yet.
  - Multi-machine physical LAN/Tailscale benchmarks have not yet been recorded on separate physical hosts (remote integration tests ran over `127.0.0.1` loopback).
  - Tailscale discovery (`tailscale status --json`) was tested via fixture parsing rather than a live tailnet.

---

## Roadmap

- **Implemented (P0 + P1):** Device registration & SSH/Tailscale discovery, SSH/SFTP execution, local/remote CPU/RAM/GPU profiling, cost-based placement with hysteresis, declared I/O staging/retrieval, `plan` dry-run, `.microcompute.yaml` presets, safe pre-exec fallback, `doctor`, `benchmark`, `stats`, shell completions, `--json` output, and native Windows GUI Setup Wizard.
- **Planned (P2):** Content-addressed result caching, WASM execution capsules, battery/thermal-aware scheduling, Wake-on-LAN integration, and SDK/MCP bindings.

---

## License, Documentation & Media Kit

- **License & Attribution:** [LICENSE](LICENSE) (MIT) &bull; [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md) (`rileyhilliard/rr`, `shirou/gopsutil`, `pkg/sftp`)
- **Documentation:** [ARCHITECTURE.md](ARCHITECTURE.md) &bull; [BENCHMARKS.md](BENCHMARKS.md) &bull; [SECURITY.md](SECURITY.md) &bull; [CHANGELOG.md](CHANGELOG.md) &bull; [CONTRIBUTING.md](CONTRIBUTING.md)
- **Machine-Readable & Web Index:** [CITATION.cff](CITATION.cff) &bull; [microcompute.metadata.json](microcompute.metadata.json) &bull; [docs/index.html](docs/index.html) &bull; [docs/llms.txt](docs/llms.txt)
- **Creator & Press Kit:** [media/README.md](media/README.md) (summaries, pitch hooks, short-form video script, social captions, vector logo, and clean screenshots)
- **Discoverability Audit:** Run `go run ./cmd/microcompute-audit --live-api` and inspect [DISCOVERY_REPORT.md](DISCOVERY_REPORT.md)
