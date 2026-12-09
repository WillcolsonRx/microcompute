# MicroCompute Press & Creator Kit

## Product Factsheet
- **Project Name:** MicroCompute
- **Tagline:** Your devices. One compute pool.
- **Category:** CLI Developer Tool / Cost-Aware Remote Execution / Homelab Compute Pooling
- **Language:** Go (`CGO_ENABLED=0`)
- **License:** MIT License (with upstream attribution in `THIRD_PARTY_NOTICES.md`)
- **Latest Release:** `v0.1.2` — https://github.com/WillcolsonRx/microcompute/releases
- **Platforms:** Windows (`amd64`, `arm64` CLI + GUI Setup `.exe`), Linux (`amd64`, `arm64`), macOS (`amd64`, `arm64`)
- **Upstream Foundations:** `rileyhilliard/rr` (SSH/config helpers), `shirou/gopsutil` (local hardware probe), `pkg/sftp` (pure-Go SFTP)

## 15–30 Second Short-Form Video Script

**[0:00 – 0:04] Hook (Show laptop next to terminal or `demo.gif`)**
> "Your desktop GPU sits idle while your laptop fans scream during builds or FFmpeg runs—but blindly SSHing slow files makes things *worse*."

**[0:04 – 0:11] Solution (Show `microcompute devices` / `architecture.svg`)**
> "MicroCompute is a single 7 MB Go binary that turns your own machines into one compute pool over plain SSH and SFTP—zero Docker, zero Kubernetes, zero server daemons."

**[0:11 – 0:21] Differentiation (Split screen: Case 1 `desktop` vs Case 2 `local`)**
> "Before moving anything, it checks CPU, RAM, latency, and SFTP speed. Heavy clip over fast LAN? Offloads to `desktop`. Giant file over slow Wi-Fi? It proves transfer loses and runs **locally**."

**[0:21 – 0:28] Trust + CTA (Show Windows GUI installer or `github.com/WillcolsonRx/microcompute`)**
> "Strict `known_hosts` checks, declared I/O only, and a native Windows setup wizard. Open-source MIT—check out MicroCompute on GitHub."

## Creator Assets Checklist
- Use [demos/demo.gif](demos/demo.gif) for B-roll of the two placement cases.
- Use [vertical-promo.png](vertical-promo.png) as a full-screen 9:16 visual card for Shorts/Reels/TikTok.
- Use [screenshots/installer-wizard-grid.png](screenshots/installer-wizard-grid.png) when demonstrating Windows zero-friction onboarding.
- Use [social-preview.png](social-preview.png) for newsletter thumbnails and link cards.
