# MicroCompute — Fact-Checked Project Summaries

## One-Line Pitch
**MicroCompute** is a single-binary (~7.2 MB), agentless Go CLI that borrows CPU, RAM, and GPU capacity from your own trusted machines over SSH and SFTP—only offloading when moving files and running remotely actually finishes faster than staying local.

## 50-Word Summary
MicroCompute pools your laptop, desktop, workstation, and homelab machines over existing SSH and Tailscale connections without Docker, Kubernetes, or background daemons. Unlike ordinary SSH runners, it estimates connection, SFTP file transfer, queue, and compute times against local execution, automatically staying local whenever network transfer overhead outweighs remote speedups.

## 150-Word Summary
Developers frequently own a fast desktop or homelab server sitting idle while compiling builds, transcoding media, or processing batches on a slower laptop. Existing tools either require full cluster orchestrators like Kubernetes, rely on remote daemons, or blindly ship jobs to any available SSH host even when transferring input files wastes more time than it saves.

MicroCompute solves this with a single ~7.2 MB Go binary (plus an optional dark-mode Windows GUI Setup Wizard) that layers over standard OpenSSH (`~/.ssh/known_hosts`, `~/.ssh/config`) and SFTP. Before executing, `microcompute plan` and `microcompute run` measure CPU speed, free memory, GPU presence, SSH round-trip time, and SFTP throughput to compute `Connect + Input Transfer + Queue + Execution + Output Transfer` versus local runtime. Only declared `--input` files are staged into isolated job directories, strict secret-file guards block `.ssh`/`.env` leaks, and when local is faster, MicroCompute keeps execution on your laptop automatically.

## Three Fact-Based Content Hooks
1. **The Counterexample Hook:** *"Any SSH script can run a command on your desktop. MicroCompute is smart enough to refuse when uploading your 4K video over slow Wi-Fi makes remote execution slower than your laptop."*
2. **The Zero-Daemon Hook:** *"No Docker, no Kubernetes, no Python runtime, no background agent installed on your servers. If a machine speaks standard SSH + SFTP, a 7.2 MB binary turns your devices into one compute pool."*
3. **The Pure-Go Windows Hook:** *"Runs natively on Windows without WSL or `rsync`, ships a pure-Go GDI+ Setup Wizard (`~10 MB`), and respects OpenSSH `known_hosts` and Tailscale peers out of the box."*

## Honest Scope & Verified Boundaries
- **Verified today:** `windows/amd64` unit + GUI installer core tests + localhost SSH/SFTP/`known_hosts` end-to-end integration tests, plus CI builds/tests across `ubuntu-latest`, `macos-latest` (`-race`), and `windows-latest`.
- **Measured benchmarks (`windows/amd64`, Go 1.27.4, localhost loopback):** `7.22 MB` CLI binary, `27.8 ms` median warm startup, `8.64 MB` working set during `benchmark`, `3.38 µs` scheduler decision overhead, `324.3 ms` per 1 MiB bidirectional SFTP loopback round-trip.
- **Not yet tested:** Physical multi-machine LAN/WAN benchmarks (integration tests used `127.0.0.1` loopback), remote POSIX hardware probing on Windows SSH servers without POSIX utilities.
