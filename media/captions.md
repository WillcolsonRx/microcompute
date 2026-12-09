# Ready-to-Use Social & Community Post Drafts

> Note: Maintainer drafts prepared for organic sharing. Verify release links and tailor to community guidelines before posting.

---

## X / Twitter (Concise Thread Starter)
Built MicroCompute — an open-source (~7.2 MB) Go CLI to pool CPU/RAM/GPU across your own devices over plain SSH & SFTP.

Instead of just picking "any free host", `microcompute plan` weighs:
Connect + Input Xfer + Queue + Exec + Output Xfer

So if slow Wi-Fi makes remote execution slower than running locally, it refuses to offload and stays local.

Zero daemons. Strict `known_hosts`. Native Windows/Linux/macOS + Windows GUI Setup Wizard.
MIT Licensed: https://github.com/WillcolsonRx/microcompute

---

## Reddit (`r/selfhosted` / `r/homelab` / `r/golang`) — Draft
**Title:** MicroCompute: Single-binary Go CLI for cost-aware compute offloading over SSH/SFTP (no daemons, knows when NOT to offload)

Hey folks — I built **MicroCompute** (`https://github.com/WillcolsonRx/microcompute`) to scratch a practical itch: using an idle desktop/homelab box from a laptop without spinning up Kubernetes, Docker Swarm, or background agents.

What makes it different from `rsync && ssh` or `rr`:
- **Transfer-cost-aware scheduler:** Compares `Connect + Input Transfer + Queue + Exec + Output Transfer` against local completion time. Run `microcompute plan --input file --output out -- <cmd>` first to see the math. When network overhead dominates, it deliberately stays **local**.
- **Declared I/O only over pure-Go SFTP:** Stages only `--input` paths into isolated job dirs, streams output, and pulls `--output` files atomically. Sensitive paths (`.ssh`, `.aws`, `.env`, keys) are blocked by default.
- **No remote daemon / strict SSH trust:** Works over standard OpenSSH (`~/.ssh/known_hosts`, `~/.ssh/config`, `ProxyJump`) plus optional Tailscale peer discovery (`microcompute init --auto-add`).
- **Windows + Linux + macOS:** Pure Go CLI (~7.2 MB) plus a native Windows GDI+ GUI Setup Wizard in GitHub Releases (`microcompute-setup-amd64.exe`).

Honest limitations: remote hardware probing expects a POSIX shell (Linux/macOS remotes), and multi-host benchmarks were run over localhost SSH+SFTP loopback so far (not yet separate physical machines). Feedback and PRs welcome!

---

## LinkedIn Draft
Developers often sit in front of a thin laptop while a much faster workstation or homelab node sits idle on the same LAN or Tailscale network. Most existing tools require cluster infrastructure or ship jobs blindly without weighing file transfer latency.

I just open-sourced **MicroCompute** (MIT, Go): a ~7.2 MB agentless CLI and Windows installer that builds a private compute pool across devices you already trust over standard SSH and SFTP. Before running a command, its scheduler models connection setup, SFTP input/output transfer cost, and CPU/RAM/GPU telemetry—offloading when remote wins, and transparently staying local when network transfer eats the speedup.

Repo & reproducible benchmarks: https://github.com/WillcolsonRx/microcompute

---

## Hacker News (`Show HN`) — Draft
**Title:** Show HN: MicroCompute – Cost-aware CLI workload offloading over SSH and SFTP

Links: https://github.com/WillcolsonRx/microcompute

MicroCompute is a single Go binary (~7.2 MB) that decides whether a command should execute locally or on another trusted machine over standard SSH and SFTP. Unlike `rsync && ssh` or cluster schedulers, it installs no remote daemon and compares `Connect + Input Transfer + Queue + Exec + Output Transfer` against local execution—explicitly keeping heavy-I/O / slow-link jobs local when remote transfer outweighs CPU speedup. Supports `plan --explain` dry-runs, `.microcompute.yaml` presets, `--json` output, and Tailscale peer discovery. Built extending SSH helpers from `rileyhilliard/rr` with `gopsutil` and `pkg/sftp`.

---

## YouTube Shorts / Instagram Reels Caption
Your desktop GPU sits idle while your laptop fans scream — but blindly shipping large files over SSH can actually make jobs *slower*.

MicroCompute is an open-source (~7 MB) Go CLI that checks CPU, RAM, latency, and SFTP speed before moving anything—offloading heavy compute over SSH, and staying local when transfer overhead wins.

GitHub: https://github.com/WillcolsonRx/microcompute
#opensource #golang #homelab #selfhosted #devtools #cli #tailscale #ssh
