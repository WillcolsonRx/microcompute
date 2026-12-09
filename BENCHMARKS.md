# MicroCompute Benchmarks and Measurements

All measurements below were directly observed on the development test environment. No multi-machine physical LAN/WAN numbers are fabricated; remote SSH/SFTP timings were measured against an in-process Go SSH + SFTP server over `127.0.0.1` loopback.

## Test Environment

- **CPU:** 11th Gen Intel(R) Core(TM) i5-1155G7 @ 2.50GHz (8 logical cores)
- **OS / Arch:** `windows/amd64`
- **RAM:** 7,834 MB total (~799 MB free during test run)
- **Go Toolchain:** `go1.27.4 windows/amd64` (`CGO_ENABLED=0`)

## Binary Sizes

Built with `go build -ldflags="-s -w -X main.version=0.1.0" ./cmd/microcompute`:

| Target | Stripped Binary Size | Notes |
| --- | --- | --- |
| `windows/amd64` | **7,574,528 bytes (~7.22 MB)** | Unstripped: 11,067,904 bytes (~10.56 MB) |
| `linux/amd64` | **7,176,352 bytes (~6.84 MB)** | Cross-compiled; not executed on Linux host |
| `darwin/arm64` | **6,860,402 bytes (~6.54 MB)** | Cross-compiled; not executed on macOS host |

## Runtime, Memory, and Micro-Benchmarks

| Metric | Observed Result | Measurement Method |
| --- | --- | --- |
| CLI cold startup (`version`) | **1,195.0 ms** | First launch on Windows |
| CLI warm startup (`version`, 5 runs) | **24.43 – 56.34 ms** (median **27.81 ms**) | Repeated `Measure-Command` |
| Active / Peak Working Set (`benchmark`) | **8.64 MB** | Observed via `.WorkingSet64` / `.PeakWorkingSet64` |
| Placement scheduler (`BenchmarkDecide-8`) | **3,380 ns/op**, 1,224 B/op, 21 allocs/op | `go test -bench=BenchmarkDecide` |
| Local hardware profiler (before opt) | **388.67 ms/op**, 187,485 B/op | Sequential `gopsutil` + 150ms CPU delta |
| Local hardware profiler (after opt) | **164.04 ms/op**, 188,153 B/op (**2.37x faster**) | Concurrent sub-probes + 80ms CPU delta |
| CLI local `run` overhead (`cmd /C echo`) | **318 ms -> 81 ms** (`total=121ms`, `exec=40ms`) | Before vs after `ProfileLocal` optimization |
| Loopback SSH+SFTP 1 MiB round-trip (`BenchmarkRemoteSFTP1MB-8`) | **324.30 ms/op** (~6.2 MB/s bidirectional) | 1 MiB upload + 1 MiB download over encrypted `127.0.0.1` SSH/SFTP |
| Local CPU micro-benchmark (`microcompute benchmark`) | **33.4M – 38.5M ops/s** | 250ms 8-worker SHA-256 loop |

## Placement Proof Scenarios (`TestReproduciblePlacementScenarios`)

Verified via `go test -v -run TestReproduciblePlacementScenarios ./internal/orchestrator`:

1. **Offload Wins:** Constrained local profile (historical 12s exec) vs capable remote desktop (32 cores, historical 2s exec, 100 MB/s benchmarked link, 56 KiB declared input/output) -> MicroCompute selects `desktop`, transfers input via SFTP, executes remotely, retrieves output (`result.txt`), and cleans up the remote sandbox.
2. **Local Wins (Counterexample):** Large declared payload (15 MiB input + 15 MiB output) over a slow link (512 KiB/s, 40ms RTT) -> transfer cost (~60s) outweighs compute savings (3s local vs 0.5s remote) -> MicroCompute rejects offloading and selects `local`.

## Reproducing Locally

```bash
go test -count=1 ./...
go test -bench=. -benchmem ./internal/scheduler ./internal/orchestrator
```
