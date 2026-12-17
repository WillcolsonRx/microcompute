# MicroCompute Benchmarks and Measurements

## Real job: FFmpeg transcode on one Linux cloud machine

**Result:** Direct FFmpeg took a median of **2,323.1 ms**; the same job through MicroCompute took **2,351.5 ms**. The median within-pair difference was **+9.4 ms** (+0.5% as the median of the per-pair percentages). This measures local wrapping overhead, not whether a second machine would be faster.

| Invocation | Median wall time | Min–max wall time | Runs |
| --- | ---: | ---: | ---: |
| FFmpeg directly | 2,323.1 ms | 1,993.2–2,672.8 ms | 11 |
| `microcompute --json run` | 2,351.5 ms | 2,011.7–3,079.0 ms | 11 |

- **Date and environment:** 2026-12-17. One Linux x86-64 cloud environment (Debian 13, kernel 6.18.64); AMD EPYC 7763 CPU model exposed to the guest, 9 logical CPUs visible, 9.7 GiB reported memory. Go 1.27.5, Python 3.12.16, and FFmpeg 7.1.6 with libx264. MicroCompute built from [`b2b18b4`](https://github.com/WillcolsonRx/microcompute/commit/b2b18b471181f8f2dcecb042fd50bcb7690582af).
- **Workload:** Generate an 8-second, 24 fps, 1280×720 synthetic H.264 clip once; then transcode its video to 854×480 with libx264, medium preset, CRF 23, and two encoder threads. The input was 2,373,755 bytes; each output was 716,388 bytes. Direct and wrapped runs used the same FFmpeg command and all 22 measured outputs matched byte-for-byte by SHA-256.
- **Timing:** Wall time from subprocess launch to exit using Python's monotonic clock. Two warm-up pairs excluded, then 11 sequential pairs with invocation order alternating. Fixture generation, deletion of a prior output, and checksum verification were outside the timer. The wrapped run used a temporary config with no remote devices; all runs confirmed local placement with zero transfer and no fallback. The timed path includes MicroCompute startup and reporting.
- **Limits:** One guest and one clip; host contention was not controlled. Paired differences ranged from -222.6 to +957.3 ms, so do not treat the median as a precise general overhead bound. These are not physical-network, cold-start, or remote-offload measurements. The older Windows and loopback results below are separate and not directly comparable.

**Reproduce** with Go, Python 3.11+ and FFmpeg with libx264 from a source checkout:

```sh
go build -o ./microcompute-bench ./cmd/microcompute
python3 benchmarks/ffmpeg_local.py ./microcompute-bench --pairs 11 > ffmpeg-local.csv
```

[Reproduction script](benchmarks/ffmpeg_local.py) · [Raw measurements](benchmarks/ffmpeg-local-linux-2026-12-17.csv).

## Earlier Windows and loopback measurements

The following measurements were made on the Windows development environment. SSH/SFTP tests used an in-process endpoint on `127.0.0.1`, not separate physical machines.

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
