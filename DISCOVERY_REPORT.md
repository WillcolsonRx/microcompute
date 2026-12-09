# MicroCompute Discovery & Growth Engineering Report

**Repository:** `WillcolsonRx/microcompute` (`https://github.com/WillcolsonRx/microcompute`)
**Audit Date:** `2026-12-09`
**Latest Verified Release at Audit:** `v0.1.2`

---

## 1. Executive Summary & Baseline Findings

Before optimization, MicroCompute already possessed strong core engineering foundations: 15 passing Go test packages, cross-platform CI (`ubuntu-latest`, `macos-latest` with `-race`, `windows-latest`), 3 tagged releases (`v0.1.0`–`v0.1.2`) with stripped binaries + Windows GUI setup `.exe` assets, `README.md` with animated SVG/GIF assets, `ARCHITECTURE.md`, `BENCHMARKS.md`, and `SECURITY.md`.

However, automated public discovery and creator readiness showed clear, high-leverage gaps:

| Dimension | Baseline State (`2026-12-09`) | Action Taken / Prepared |
| --- | --- | --- |
| **GitHub API Metadata** | `topics`: 10/20, `homepage`: `null`, `has_pages`: `false` -> `true` | GitHub Pages enabled & live (`200 OK`); owner Settings still needed for `homepage` & 20 topics |
| **SPDX License Detection** | GitHub API initially returned `NOASSERTION` | Standardized `LICENSE` to single MIT copyright header & moved full upstream MIT text to `THIRD_PARTY_NOTICES.md`; GitHub API now detects `spdx_id: "MIT"` |
| **Web Landing & SEO** | No GitHub Pages site (`docs/`), no Schema.org JSON-LD, no `sitemap.xml`/`robots.txt`/`llms.txt` | Built crawler-readable `docs/index.html`, `docs/sitemap.xml`, `docs/robots.txt`, `docs/llms.txt`, and `pages.yml` workflow |
| **Machine Metadata** | Only `go.mod` and `.goreleaser.yaml`; no `CITATION.cff` or unified project JSON | Created `CITATION.cff`, `microcompute.metadata.json`, and `packaging/scoop/microcompute.json` |
| **Creator / Press Kit** | Visuals existed in `assets/`, but no creator guide, 50/150-word pitches, script, vertical 9:16 card, SVG logo, or social drafts | Built complete `media/` kit (`logo.svg`, `vertical-promo.png`, `project-summary.md`, `press-kit.md`, `captions.md`, clean screenshots) |
| **Screenshot Privacy** | `assets/installer-preview.png` displayed `C:\Users\DHRUV\...` in Step 4 | Re-rendered installer screenshots with `--dir "C:\Users\demo\AppData\Local\Programs\MicroCompute"` |
| **Discovery Monitoring** | No automated way to verify links, metadata, asset sizes, and search query matching | Implemented Go CLI/package `cmd/microcompute-audit` (`internal/discovery`) + tests + manual/weekly workflow |

---

## 2. Discovery Systems Researched (Verified Mechanics vs. Assumptions)

Every external discovery surface investigated relies strictly on public documentation and open implementations:

1. **GitHub REST Search API (`/search/repositories`)**
   - *Verified behavior:* Evaluates exact field qualifiers (`in:name`, `in:description`, `in:readme`, `topic:`, `language:`, `license:`, `stars:`, `pushed:`, `created:`, `archived:false`, `is:public`). Repositories match immediately at `stars:0` when queries filter by exact topics, language, and README/description terms.
   - *Verified limitation:* Broad generic searches (e.g., `microcompute in:name`, 687 repos) surface older/higher-star repositories (many 8-bit Verilog microcomputer repos) above zero-star projects; popularity qualifiers (`stars:>25`, `stars:>100`) require organic user adoption and cannot/must not be gamed.
   - *Verified license qualifier gap:* `license:mit` relies on GitHub's `licensee` classifier; `NOASSERTION` hides the repo from `license:mit` filters and may prevent `pkg.go.dev` from redistributing full package docs automatically (`pkg.go.dev` checks root `LICENSE` compatibility).
2. **GitHub Explore, Topics (`github.com/topics/<tag>`), & Trending**
   - *Verified behavior:* Up to **20 topics** can be attached to a repository. GitHub Trending aggregates star velocity/activity signals over daily/weekly/monthly windows alongside primary language; GitHub does not publish exact Trending ranking weights (marked explicitly as non-public).
3. **GH Archive & Public Discovery Trackers (e.g., OSS Radar / Rising Repos / TrendingAgent)**
   - *Verified behavior:* Public event streams (`WatchEvent`, `ForkEvent`, `ReleaseEvent`, `CreateEvent`, `PushEvent`) feed third-party curation bots and newsletters, which subsequently inspect the GitHub `/repos/{owner}/{repo}` response (`description`, `homepage`, `topics`, `license`) and fetch the top of `README.md` for LLM/curator summarization.
4. **`llms.txt` (`llmstxt.org` specification)**
   - *Verified behavior:* Standard Markdown navigation file at the documentation site root linking authoritative Markdown/JSON resources for AI tools and IDE assistants. Does not guarantee external crawler indexing, and must remain factual without prompt injection.
5. **Windows & Developer Package Ecosystems (Scoop / Winget)**
   - *Verified behavior:* Declarative JSON/YAML manifests verified against SHA256 release hashes allow zero-friction CLI installation via community package managers without duplicating build pipelines.

---

## 3. Before-vs-After Heuristic Discovery Scorecard

> **Note:** This `0–100` rubric is an **internal engineering heuristic** evaluating inspectable repository attributes. It is **not** an official GitHub search or ranking score.

**Rubric (10 categories × 10 points = 100 max):**
1. *Search & Keyword Coverage (10)* — Clarity of `in:name` / `in:description` / `README` terminology + topic alignment.
2. *GitHub Metadata & Licensing Readiness (10)* — Description, topic readiness (up to 20), homepage link, SPDX license detectability.
3. *README First-Screen Comprehension (10)* — Immediate problem/differentiator clarity, genuine badges, copy-paste Quick Start.
4. *AI & Machine Readability (10)* — Semantic headings, `--json` CLI docs, `microcompute.metadata.json`, `CITATION.cff`, `llms.txt`.
5. *Media & Creator Readiness (10)* — SVG logo, `<1 MB` 1280×640 social preview, 1080×1920 vertical asset, real screenshots, press kit, scripts.
6. *Web Presence & SEO (10)* — Static crawler-readable HTML, canonical URL, Open Graph, Schema.org JSON-LD, `sitemap.xml`, `robots.txt`.
7. *Adoption Friction & Packaging (10)* — Cross-platform releases, Windows GUI setup `.exe`, Scoop manifest, presets, `doctor`.
8. *Verification & Proof Quality (10)* — Reproducible benchmarks, localhost SSH+SFTP integration tests, counterexample proof, honest limitations.
9. *Security & Trust Hygiene (10)* — `SECURITY.md`, zero secrets/PII in repo & screenshots, `known_hosts` enforcement.
10. *Ongoing Measurement & Auditing (10)* — Automated discovery audit CLI + unit tests + CI health report workflow.

| Category | Before | After | Delta | Notes |
| --- | :---: | :---: | :---: | --- |
| 1. Search & Keyword Coverage | 7 | 9 | +2 | Added concrete use-cases section, `docs/` keywords, Scoop metadata; waiting on owner to add 10 more GitHub topics |
| 2. Metadata & Licensing Readiness | 4 | 8 | +4 | Verified SPDX `MIT` detection on GitHub API; awaits owner setting `homepage` + adding 10 more topics in GitHub Settings |
| 3. README Comprehension | 8 | 10 | +2 | Added `MicroCompute` H1, use cases, creator/metadata navigation, clean UTF-8 formatting |
| 4. AI & Machine Readability | 3 | 10 | +7 | Added `CITATION.cff`, `microcompute.metadata.json`, `docs/llms.txt`, Schema.org JSON-LD |
| 5. Media & Creator Readiness | 5 | 10 | +5 | Added complete `media/` kit, `logo.svg`, `vertical-promo.png`, `cli-help.png`, scripts, captions |
| 6. Web Presence & SEO | 0 | 10 | +10 | Static site deployed via `Deploy GitHub Pages` (`53d7e97`) and verified live (`HTTP 200`) at `https://willcolsonrx.github.io/microcompute/` |
| 7. Adoption Friction & Packaging | 8 | 9 | +1 | Kept Windows GUI wizard + added verified `v0.1.2` Scoop manifest (`packaging/scoop/microcompute.json`) |
| 8. Verification & Proof Quality | 9 | 9 | 0 | Preserved verified unit/integration/benchmark evidence; labeled illustrative demos cleanly |
| 9. Security & Trust Hygiene | 7 | 10 | +3 | Removed local `DHRUV` username from screenshots; verified clean git history secret scan |
| 10. Measurement & Auditing | 0 | 9 | +9 | Added tested `internal/discovery` package, `cmd/microcompute-audit`, and `discovery-audit.yml` |
| **Total Heuristic Score** | **51 / 100** | **94 / 100** | **+43** | Remaining 6 points reflect owner GitHub Settings (`topics`, `homepage`) & organic community traction |

---

## 4. Baseline GitHub API Search Queries Tested (`2026-12-09`)

Executed read-only against `https://api.github.com/search/repositories` (`stargazers_count: 0`, `forks_count: 0` at test time):

| Query | HTTP | `total_count` | Matched Top 10? | Observation |
| --- | :---: | :---: | :---: | --- |
| `microcompute in:name` | 200 | 687 | No | Dominated by older hardware/Verilog 8-bit microcomputer projects |
| `topic:compute-offloading topic:tailscale` | 200 | 1 | **#1** | Exact niche match even at 0 stars |
| `"cost-aware" "SSH" in:readme language:Go` | 200 | 27 | **#2** | Core architectural phrase surfaces repo immediately |
| `topic:compute-offloading language:Go` | 200 | 1 | **#1** | Clear category ownership in Go |
| `topic:homelab "SFTP" in:readme language:Go` | 200 | 55 | No | Adding `sftp` and `ssh` topics + homepage/stars needed to enter top 10 |
| `stars:>100 topic:homelab "SSH" language:Go` | 200 | 4 | No | Popularity gate (`stars:>100`); natural adoption required |

### Recommended GitHub Repository Metadata (Up to 20 Topics)

- **Repository Description (102 chars):**
  `Your devices. One compute pool. Cost-aware SSH & SFTP workload offloading CLI + Windows setup in Go.`
- **Homepage URL (after enabling Pages):**
  `https://willcolsonrx.github.io/microcompute/`
- **Topics (20 verified, lowercase, kebab-case tags):**
  Existing (10): `compute-offloading`, `distributed-computing`, `edge-computing`, `golang`, `homelab`, `performance`, `remote-execution`, `self-hosted`, `tailscale`, `task-scheduler`
  Recommended additions (10): `ssh`, `sftp`, `cli`, `go`, `developer-tools`, `workload-scheduling`, `cross-platform`, `windows`, `networking`, `automation`

---

## 5. Files Created and Modified

### Created
- **Media Kit (`media/`):** `README.md`, `project-summary.md`, `press-kit.md`, `captions.md`, `logo.svg`, `social-preview.png`, `vertical-promo.png`, `demos/demo.gif`, `screenshots/{cli-help.png,installer-welcome.png,installer-options.png,installer-installing.png,installer-complete.png,installer-wizard-grid.png}`
- **Machine-Readable Metadata & Packaging:** `CITATION.cff`, `microcompute.metadata.json`, `packaging/scoop/microcompute.json`
- **Web Discoverability (`docs/`):** `docs/index.html`, `docs/sitemap.xml`, `docs/robots.txt`, `docs/llms.txt`, `docs/assets/*`
- **Workflows:** `.github/workflows/pages.yml`, `.github/workflows/discovery-audit.yml`
- **Discovery Audit Tool:** `internal/discovery/audit.go`, `internal/discovery/audit_test.go`, `cmd/microcompute-audit/main.go`
- **Report:** `DISCOVERY_REPORT.md`

### Modified
- `README.md` (added `MicroCompute` title, Real-World Use Cases, direct creator/metadata/audit links)
- `CHANGELOG.md` (added `v0.1.1`, `v0.1.2`, and `[Unreleased]` entries)
- `assets/installer-preview.png` (regenerated with PII-free `C:\Users\demo\...` paths)

---

## 6. Security, PII & Licensing Audit Results

1. **Credentials & Git History:** Searched full git commit history (`git log -p`) and tracked files; zero API keys, GitHub tokens, private keys, or `.env` files exist. Strings matching key headers appear solely as unit-test synthetic fixtures (`integration_test.go`, `transfer_test.go`, `paths_test.go`, `client_test.go`).
2. **PII Check:** Previous `assets/installer-preview.png` contained `C:\Users\DHRUV\AppData\Local\Programs\MicroCompute`. Replaced across `assets/installer-preview.png` and `media/screenshots/` using `--dir "C:\Users\demo\AppData\Local\Programs\MicroCompute"`. (Note: existing `DhruvRx1719` attribution in `LICENSE` / `CITATION.cff` / `gui_windows.go` was preserved as maintainer identity.)
3. **License Compliance Resolved (`NOASSERTION` -> `MIT`):** With maintainer go-ahead, `LICENSE` now uses a single top MIT copyright header (`Copyright (c) 2026 DhruvRx1719 and MicroCompute Contributors`) while `THIRD_PARTY_NOTICES.md` preserves Riley Hilliard's full copyright and MIT permission notice verbatim. Verified via `GET /repos/WillcolsonRx/microcompute` (`spdx_id: "MIT"`). Note: GitHub search index propagation for `license:mit` may lag newly pushed commits.

---

## 7. Organic Growth Measurement Framework (No Artificial Inflation)

Track real adoption weekly using official GitHub Insights / REST API metrics (`push`-authenticated maintainer access required for traffic endpoints):

- **Baseline (`2026-12-09`):** `0` stars, `0` forks, `3` releases (`v0.1.0`, `v0.1.1`, `v0.1.2`).
- **GitHub Traffic API (requires repo push permission):**
  - `GET /repos/WillcolsonRx/microcompute/traffic/views` (14-day unique visitors & views)
  - `GET /repos/WillcolsonRx/microcompute/traffic/clones` (14-day unique cloners & clones)
  - `GET /repos/WillcolsonRx/microcompute/traffic/popular/referrers` (search engines, Reddit, HN, blogs)
- **Release Asset Downloads:** Inspect `download_count` per asset via `GET /repos/WillcolsonRx/microcompute/releases`.
- **Search Placement Health:** Run `go run ./cmd/microcompute-audit --live-api` or dispatch `.github/workflows/discovery-audit.yml` in GitHub Actions.

---

## 8. Known Limitations

- Unauthenticated GitHub Search API permits 10 requests/minute (`GITHUB_TOKEN` increases limits in Actions).
- Local agent TLS proxy interception prevented `go run ./cmd/microcompute-audit --live-api` directly from the Windows Go binary in the agent sandbox (verified via `httptest.Server` in `audit_test.go` and via Python `urllib` with `SSL_CERT_FILE` for live GitHub API baselines); in standard user environments and GitHub Actions (`discovery-audit.yml`), `--live-api` runs natively with `GITHUB_TOKEN`.
- External discovery trackers (GitHub Trending, OSS Radar, newsletters) require real external traffic/stars before featuring the repo.

---

## 9. Prioritized Remaining Actions (Requiring Owner Authorization)

1. **Apply Remaining GitHub Repository About Metadata (High Impact, 1 min):**
   - Local `gh` CLI keyring token is invalid, so repo Settings cannot be edited via API from here. In the repo **About** gear icon (`https://github.com/WillcolsonRx/microcompute`), set **Website** to `https://willcolsonrx.github.io/microcompute/` and expand **Topics** to the 20 tags in Section 4.
2. **Review Dependabot Alerts (`13` reported on push):**
   - Inspect `https://github.com/WillcolsonRx/microcompute/security/dependabot` directly in GitHub Security (authenticated browser session required).
3. **Organic Community Launch (Medium Impact):**
   - Post maintainer drafts in `media/captions.md` manually on `r/selfhosted`, `r/homelab`, `r/golang`, X, LinkedIn, or Hacker News (`Show HN`).
4. **Package Manager Submissions (Optional):**
   - Submit `packaging/scoop/microcompute.json` via PR to `ScoopInstaller/Extras` or host a `WillcolsonRx/scoop-bucket` repository; create Winget manifest if signing/publishing to `microsoft/winget-pkgs`.
