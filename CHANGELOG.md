# Changelog

## [Unreleased]

### Added
- **Content-Creator Media Kit (`media/`)**: Original vector logo (`media/logo.svg`), `1280×640` social card, `1080×1920` vertical promo visual (`media/vertical-promo.png`), fact-checked summaries, 3 technical hooks, 15–30s short-form video script, social/community post drafts, and clean PII-free installer + CLI screenshots (`media/screenshots/`).
- **All-OS Packaging & Machine-Readable Metadata**: Added GoReleaser `nfpms` (`.deb`, `.rpm`, `.apk`), macOS universal `.pkg` builder (`scripts/build-macos-pkg.sh`), Winget manifests (`packaging/winget/`), Homebrew Formula (`packaging/homebrew/`), Arch AUR `PKGBUILD` (`packaging/aur/`), Scoop manifest (`packaging/scoop/`), CI snapshot package smoke test (`package-smoke`), `CITATION.cff`, and `microcompute.metadata.json`.
- **Web Discoverability Site (`docs/`)**: Crawler-readable static landing page (`docs/index.html` with Open Graph, canonical link, and Schema.org `SoftwareApplication` JSON-LD), `docs/sitemap.xml`, `docs/robots.txt`, `docs/llms.txt`, and `.github/workflows/pages.yml`.
- **Discovery Health Utility (`cmd/microcompute-audit`, `internal/discovery`)**: Automated local + optional read-only GitHub API discovery auditor, unit tests, and manual/weekly `.github/workflows/discovery-audit.yml`.
- **Discoverability Documentation**: Updated `README.md` (Real-World Use Cases, direct creator/metadata links) and `DISCOVERY_REPORT.md`.

### Security & Hygiene
- Re-captured Windows installer preview screenshots (`assets/installer-preview.png` and `media/screenshots/`) using `C:\Users\demo\AppData\Local\Programs\MicroCompute` instead of a local user account path.

## v0.1.2

### Added
- Animated SVG topology/pipeline visuals (`assets/hero.svg`, `assets/architecture.svg`), animated CLI placement demo (`assets/demo.gif`), `1280×640` social card (`assets/social-preview.png`), and Windows GUI setup preview grid (`assets/installer-preview.png`).

## v0.1.1

### Added
- Pure-Go Windows GUI Setup Wizard & Uninstaller (`cmd/microcompute-setup`, `internal/installer`) with per-monitor DPI scaling, automatic `PATH` registration, SSH/Tailscale discovery, PowerShell completions, `--silent` mode, and Windows release artifacts (`microcompute-setup-amd64.exe`, `microcompute-setup-arm64.exe`).

## v0.1.0 (Initial Release Candidate)

### Implemented
- **Core CLI (`cmd/microcompute`, `internal/cli`)**: `init`, `device add/remove`, `devices`, `doctor`, `benchmark`, `plan`, `run`, `stats`, and `version` with `--json` support.
- **Hardware & Network Profiling (`internal/profiler`, `internal/network`)**: Cross-platform local profiling via `gopsutil/v4`, batched remote SSH profiling (CPU cores, load, RAM, NVIDIA GPU), SSH RTT measurement, SFTP upload/download throughput benchmarking, and optional `tailscale status --json` peer discovery.
- **Cost-Based Placement Scheduler (`internal/scheduler`)**: Models connection overhead, input transfer, queue delay, execution time, and output transfer with anti-thrashing hysteresis (`min_speedup_ratio`, `min_benefit`), RAM/GPU hard filters, and explicit cold-start vs historical confidence tracking.
- **Pure-Go Transfer & Execution (`internal/transfer`, `internal/exec`, `internal/orchestrator`)**: Validated SFTP input staging and atomic output retrieval inside isolated per-job directories, sensitive-path guardrails, shell-safe remote quoting, direct-argv local execution, pre-execution safe fallback, and persistent run history (`internal/history`).
- **Verification**: Unit tests across all internal packages plus real localhost SSH + SFTP + `known_hosts` end-to-end integration tests.
