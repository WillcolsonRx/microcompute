package discovery

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Status represents the outcome of an individual discovery check.
type Status string

const (
	StatusPass        Status = "pass"
	StatusWarn        Status = "warn"
	StatusFail        Status = "fail"
	StatusUnavailable Status = "unavailable"
)

// Options configures a discovery audit run.
type Options struct {
	RepoDir    string
	Repository string // owner/name, e.g. "WillcolsonRx/microcompute"
	LiveAPI    bool
	APIBaseURL string        // defaults to "https://api.github.com"
	HTTPClient *http.Client  // optional custom client
	QueryDelay time.Duration // delay between search queries to respect rate limits
}

// CheckResult captures a single discovery or readiness audit item.
type CheckResult struct {
	ID       string `json:"id"`
	Category string `json:"category"`
	Title    string `json:"title"`
	Status   Status `json:"status"`
	Details  string `json:"details"`
	Action   string `json:"action,omitempty"`
}

// QueryResult models a read-only GitHub repository search query check.
type QueryResult struct {
	Label       string `json:"label"`
	Category    string `json:"category"` // "zero-star" | "popularity-filtered"
	Query       string `json:"query"`
	Status      Status `json:"status"`
	HTTPStatus  int    `json:"http_status,omitempty"`
	TotalCount  int    `json:"total_count"`
	MatchedRank int    `json:"matched_rank,omitempty"` // 1-based position if present in page
	Details     string `json:"details"`
}

// Summary aggregates audit status counts.
type Summary struct {
	Pass              int `json:"pass"`
	Warn              int `json:"warn"`
	Fail              int `json:"fail"`
	Unavailable       int `json:"unavailable"`
	ReadinessScorePct int `json:"readiness_score_pct"`
}

// Report is the structured discovery audit output.
type Report struct {
	GeneratedAt      string        `json:"generated_at"`
	Repository       string        `json:"repository"`
	Summary          Summary       `json:"summary"`
	Checks           []CheckResult `json:"checks"`
	SearchSimulation []QueryResult `json:"search_simulation,omitempty"`
}

type metadataDoc struct {
	Name                string            `json:"name"`
	Tagline             string            `json:"tagline"`
	Version             string            `json:"version"`
	CanonicalRepository string            `json:"canonical_repository"`
	Homepage            string            `json:"homepage"`
	Description         string            `json:"description"`
	License             string            `json:"license"`
	Keywords            []string          `json:"keywords"`
	CLICommands         []string          `json:"cli_commands"`
	MediaAssets         map[string]string `json:"media_assets"`
}

type githubRepoResponse struct {
	FullName        string   `json:"full_name"`
	Description     string   `json:"description"`
	Homepage        string   `json:"homepage"`
	Topics          []string `json:"topics"`
	StargazersCount int      `json:"stargazers_count"`
	ForksCount      int      `json:"forks_count"`
	HasPages        bool     `json:"has_pages"`
	License         *struct {
		Key    string `json:"key"`
		Name   string `json:"name"`
		SPDXID string `json:"spdx_id"`
	} `json:"license"`
}

type githubSearchResponse struct {
	TotalCount int `json:"total_count"`
	Items      []struct {
		FullName string `json:"full_name"`
	} `json:"items"`
}

var (
	mdLinkRe   = regexp.MustCompile(`!?\[[^\]]*\]\(([^)\s]+)(?:\s+"[^"]*")?\)`)
	htmlAttrRe = regexp.MustCompile(`(?:href|src)="([^"]+)"`)
	secretRe   = regexp.MustCompile(`(?i)(-----BEGIN [A-Z ]*PRIVATE KEY-----|ghp_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,}|AKIA[0-9A-Z]{16})`)
)

// Run executes local repository discovery audits and, when LiveAPI is true,
// read-only GitHub API metadata and search query diagnostics.
func Run(ctx context.Context, opts Options) (Report, error) {
	if opts.RepoDir == "" {
		opts.RepoDir = "."
	}
	if opts.Repository == "" {
		opts.Repository = "WillcolsonRx/microcompute"
	}
	if opts.APIBaseURL == "" {
		opts.APIBaseURL = "https://api.github.com"
	}
	if opts.HTTPClient == nil {
		opts.HTTPClient = &http.Client{Timeout: 12 * time.Second}
	}

	report := Report{
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
		Repository:  opts.Repository,
	}

	report.Checks = append(report.Checks, checkREADME(opts.RepoDir)...)
	report.Checks = append(report.Checks, checkMetadata(opts.RepoDir)...)
	report.Checks = append(report.Checks, checkMediaKit(opts.RepoDir)...)
	report.Checks = append(report.Checks, checkWebDocs(opts.RepoDir)...)
	report.Checks = append(report.Checks, checkTrustAndLicense(opts.RepoDir)...)
	report.Checks = append(report.Checks, checkPackaging(opts.RepoDir)...)

	if opts.LiveAPI {
		apiChecks, searchResults := checkGitHubAPI(ctx, opts)
		report.Checks = append(report.Checks, apiChecks...)
		report.SearchSimulation = searchResults
	} else {
		report.Checks = append(report.Checks, CheckResult{
			ID:       "api.live_metadata",
			Category: "github-api",
			Title:    "GitHub live metadata check",
			Status:   StatusUnavailable,
			Details:  "Live GitHub API queries skipped (run with --live-api to inspect remote metadata and search ranking).",
		})
	}

	report.Summary = summarize(report.Checks)
	return report, nil
}

func summarize(checks []CheckResult) Summary {
	var s Summary
	scored := 0
	points := 0
	for _, c := range checks {
		switch c.Status {
		case StatusPass:
			s.Pass++
			scored += 2
			points += 2
		case StatusWarn:
			s.Warn++
			scored += 2
			points++
		case StatusFail:
			s.Fail++
			scored += 2
		case StatusUnavailable:
			s.Unavailable++
		}
	}
	if scored > 0 {
		s.ReadinessScorePct = (points * 100) / scored
	}
	return s
}

func checkREADME(repoDir string) []CheckResult {
	readmePath := filepath.Join(repoDir, "README.md")
	raw, err := os.ReadFile(readmePath)
	if err != nil {
		return []CheckResult{{
			ID:       "readme.exists",
			Category: "documentation",
			Title:    "README presence",
			Status:   StatusFail,
			Details:  err.Error(),
			Action:   "Add a README.md explaining purpose, installation, and usage.",
		}}
	}
	text := string(raw)
	lower := strings.ToLower(text)

	requiredPhrases := []string{"quick start", "install", "security", "license"}
	var missing []string
	for _, p := range requiredPhrases {
		if !strings.Contains(lower, p) {
			missing = append(missing, p)
		}
	}
	secCheck := CheckResult{
		ID:       "readme.sections",
		Category: "documentation",
		Title:    "README core discovery sections",
		Status:   StatusPass,
		Details:  fmt.Sprintf("README.md has %d bytes and includes Quick Start, Install, Security, and License sections.", len(raw)),
	}
	if len(missing) > 0 {
		secCheck.Status = StatusFail
		secCheck.Details = "README.md missing expected sections: " + strings.Join(missing, ", ")
		secCheck.Action = "Add explicit Quick Start, Install, Security, and License sections."
	}

	linkBroken := findBrokenLocalLinks(repoDir, text)
	linkCheck := CheckResult{
		ID:       "readme.links",
		Category: "documentation",
		Title:    "README relative links & images",
		Status:   StatusPass,
		Details:  "All local relative paths and images referenced in README.md resolve cleanly.",
	}
	if len(linkBroken) > 0 {
		linkCheck.Status = StatusFail
		linkCheck.Details = "Broken local targets in README.md: " + strings.Join(linkBroken, ", ")
		linkCheck.Action = "Fix or remove broken relative links/assets in README.md."
	}

	return []CheckResult{secCheck, linkCheck}
}

func findBrokenLocalLinks(repoDir, text string) []string {
	seen := make(map[string]struct{})
	var targets []string
	for _, re := range []*regexp.Regexp{mdLinkRe, htmlAttrRe} {
		for _, m := range re.FindAllStringSubmatch(text, -1) {
			if len(m) < 2 {
				continue
			}
			t := strings.TrimSpace(m[1])
			if t == "" || strings.HasPrefix(t, "#") || strings.HasPrefix(t, "http://") || strings.HasPrefix(t, "https://") || strings.HasPrefix(t, "mailto:") {
				continue
			}
			t = strings.SplitN(t, "#", 2)[0]
			t = strings.SplitN(t, "?", 2)[0]
			if t == "" {
				continue
			}
			if _, ok := seen[t]; !ok {
				seen[t] = struct{}{}
				targets = append(targets, t)
			}
		}
	}
	var broken []string
	for _, t := range targets {
		clean := filepath.FromSlash(strings.TrimSuffix(t, "/"))
		p := filepath.Join(repoDir, clean)
		if _, err := os.Stat(p); err != nil {
			broken = append(broken, t)
		}
	}
	return broken
}

func checkMetadata(repoDir string) []CheckResult {
	var out []CheckResult

	metaPath := filepath.Join(repoDir, "microcompute.metadata.json")
	raw, err := os.ReadFile(metaPath)
	if err != nil {
		out = append(out, CheckResult{
			ID:       "metadata.json",
			Category: "machine-readable",
			Title:    "Structured metadata JSON",
			Status:   StatusFail,
			Details:  err.Error(),
			Action:   "Create microcompute.metadata.json aligned with repository capabilities.",
		})
	} else {
		var doc metadataDoc
		if jErr := json.Unmarshal(raw, &doc); jErr != nil {
			out = append(out, CheckResult{
				ID:       "metadata.json",
				Category: "machine-readable",
				Title:    "Structured metadata JSON",
				Status:   StatusFail,
				Details:  "Invalid JSON: " + jErr.Error(),
			})
		} else {
			var issues []string
			if doc.Name == "" || doc.CanonicalRepository == "" || doc.License == "" {
				issues = append(issues, "missing name/canonical_repository/license")
			}
			if len(doc.Keywords) == 0 || len(doc.Keywords) > 20 {
				issues = append(issues, fmt.Sprintf("keyword count %d outside 1..20", len(doc.Keywords)))
			}
			for key, rel := range doc.MediaAssets {
				if _, sErr := os.Stat(filepath.Join(repoDir, filepath.FromSlash(rel))); sErr != nil {
					issues = append(issues, fmt.Sprintf("missing media_assets.%s (%s)", key, rel))
				}
			}
			if len(issues) > 0 {
				out = append(out, CheckResult{
					ID:       "metadata.json",
					Category: "machine-readable",
					Title:    "Structured metadata JSON",
					Status:   StatusFail,
					Details:  strings.Join(issues, "; "),
					Action:   "Ensure microcompute.metadata.json has valid core fields, <=20 keywords, and existing asset paths.",
				})
			} else {
				out = append(out, CheckResult{
					ID:       "metadata.json",
					Category: "machine-readable",
					Title:    "Structured metadata JSON",
					Status:   StatusPass,
					Details:  fmt.Sprintf("Valid JSON with %d keywords, %d CLI commands, and verified media paths.", len(doc.Keywords), len(doc.CLICommands)),
				})
			}
		}
	}

	citRaw, citErr := os.ReadFile(filepath.Join(repoDir, "CITATION.cff"))
	if citErr != nil {
		out = append(out, CheckResult{
			ID:       "metadata.citation",
			Category: "machine-readable",
			Title:    "CITATION.cff file",
			Status:   StatusFail,
			Details:  citErr.Error(),
			Action:   "Add CITATION.cff for academic/software citation tools.",
		})
	} else if !strings.Contains(string(citRaw), "cff-version:") || !strings.Contains(string(citRaw), "repository-code:") {
		out = append(out, CheckResult{
			ID:       "metadata.citation",
			Category: "machine-readable",
			Title:    "CITATION.cff file",
			Status:   StatusWarn,
			Details:  "CITATION.cff exists but is missing cff-version or repository-code fields.",
		})
	} else {
		out = append(out, CheckResult{
			ID:       "metadata.citation",
			Category: "machine-readable",
			Title:    "CITATION.cff file",
			Status:   StatusPass,
			Details:  "CITATION.cff valid and present.",
		})
	}

	return out
}

func checkMediaKit(repoDir string) []CheckResult {
	required := []string{
		"media/README.md",
		"media/project-summary.md",
		"media/press-kit.md",
		"media/captions.md",
		"media/logo.svg",
		"media/social-preview.png",
		"media/vertical-promo.png",
		"media/demos/demo.gif",
	}
	var missing []string
	var oversized []string
	for _, rel := range required {
		info, err := os.Stat(filepath.Join(repoDir, filepath.FromSlash(rel)))
		if err != nil {
			missing = append(missing, rel)
			continue
		}
		if rel == "media/social-preview.png" && info.Size() >= 1024*1024 {
			oversized = append(oversized, fmt.Sprintf("%s (%d bytes)", rel, info.Size()))
		}
	}
	if len(missing) > 0 || len(oversized) > 0 {
		return []CheckResult{{
			ID:       "media.kit",
			Category: "creator-assets",
			Title:    "Content-creator media kit",
			Status:   StatusFail,
			Details:  strings.TrimSpace("Missing: " + strings.Join(missing, ", ") + " Oversized: " + strings.Join(oversized, ", ")),
			Action:   "Complete required media kit files and keep social-preview.png under 1 MB.",
		}}
	}
	return []CheckResult{{
		ID:       "media.kit",
		Category: "creator-assets",
		Title:    "Content-creator media kit",
		Status:   StatusPass,
		Details:  fmt.Sprintf("All %d media kit assets present and social-preview.png is under 1 MB.", len(required)),
	}}
}

func checkWebDocs(repoDir string) []CheckResult {
	files := []string{"docs/index.html", "docs/sitemap.xml", "docs/robots.txt", "docs/llms.txt"}
	var missing []string
	for _, rel := range files {
		if _, err := os.Stat(filepath.Join(repoDir, filepath.FromSlash(rel))); err != nil {
			missing = append(missing, rel)
		}
	}
	if len(missing) > 0 {
		return []CheckResult{{
			ID:       "web.docs",
			Category: "web-discoverability",
			Title:    "Static landing site & AI index files",
			Status:   StatusFail,
			Details:  "Missing files: " + strings.Join(missing, ", "),
			Action:   "Provide static HTML landing page, sitemap.xml, robots.txt, and llms.txt in docs/.",
		}}
	}
	htmlBytes, err := os.ReadFile(filepath.Join(repoDir, "docs", "index.html"))
	if err != nil {
		return []CheckResult{{
			ID:       "web.docs",
			Category: "web-discoverability",
			Title:    "Static landing site & AI index files",
			Status:   StatusFail,
			Details:  err.Error(),
		}}
	}
	html := string(htmlBytes)
	tags := []string{`<meta name="description"`, `rel="canonical"`, `property="og:title"`, `application/ld+json`}
	var missingTags []string
	for _, t := range tags {
		if !strings.Contains(html, t) {
			missingTags = append(missingTags, t)
		}
	}
	if len(missingTags) > 0 {
		return []CheckResult{{
			ID:       "web.docs",
			Category: "web-discoverability",
			Title:    "Static landing site & AI index files",
			Status:   StatusFail,
			Details:  "docs/index.html missing SEO/metadata markers: " + strings.Join(missingTags, ", "),
		}}
	}
	return []CheckResult{{
		ID:       "web.docs",
		Category: "web-discoverability",
		Title:    "Static landing site & AI index files",
		Status:   StatusPass,
		Details:  "docs/index.html (SEO, Open Graph, Schema.org JSON-LD), sitemap.xml, robots.txt, and llms.txt verified.",
	}}
}

func checkTrustAndLicense(repoDir string) []CheckResult {
	var out []CheckResult

	licBytes, err := os.ReadFile(filepath.Join(repoDir, "LICENSE"))
	if err != nil {
		out = append(out, CheckResult{
			ID:       "trust.license",
			Category: "trust",
			Title:    "SPDX license detectability",
			Status:   StatusFail,
			Details:  "Missing LICENSE file: " + err.Error(),
		})
	} else {
		lines := strings.Split(strings.ReplaceAll(string(licBytes), "\r\n", "\n"), "\n")
		preambleCount := 0
		for _, l := range lines {
			tr := strings.TrimSpace(l)
			if strings.HasPrefix(tr, "Permission is hereby granted") {
				break
			}
			if strings.Contains(strings.ToLower(tr), "copyright") {
				preambleCount++
			}
		}
		if preambleCount > 1 {
			out = append(out, CheckResult{
				ID:       "trust.license",
				Category: "trust",
				Title:    "SPDX license detectability",
				Status:   StatusWarn,
				Details:  "LICENSE has multiple Copyright header lines before the MIT body, which causes GitHub/pkg.go.dev licensee checks to return NOASSERTION instead of MIT.",
				Action:   "Move upstream attribution notice below the MIT body or to THIRD_PARTY_NOTICES.md after maintainer approval so GitHub/pkg.go.dev detect SPDX MIT.",
			})
		} else {
			out = append(out, CheckResult{
				ID:       "trust.license",
				Category: "trust",
				Title:    "SPDX license detectability",
				Status:   StatusPass,
				Details:  "Single top copyright header in LICENSE matches standard MIT licensee detection.",
			})
		}
	}

	// Lightweight secret scan over top-level markdown/docs/media text assets
	var secretHits []string
	scanDirs := []string{repoDir, filepath.Join(repoDir, "docs"), filepath.Join(repoDir, "media"), filepath.Join(repoDir, "packaging", "scoop")}
	for _, dir := range scanDirs {
		entries, rErr := os.ReadDir(dir)
		if rErr != nil {
			continue
		}
		for _, ent := range entries {
			if ent.IsDir() {
				continue
			}
			ext := strings.ToLower(filepath.Ext(ent.Name()))
			if ext != ".md" && ext != ".html" && ext != ".json" && ext != ".yml" && ext != ".yaml" && ext != ".txt" {
				continue
			}
			if ent.Name() == "DISCOVERY_REPORT.md" {
				continue
			}
			b, fErr := os.ReadFile(filepath.Join(dir, ent.Name()))
			if fErr != nil {
				continue
			}
			if secretRe.Match(b) {
				secretHits = append(secretHits, ent.Name())
			}
		}
	}
	if len(secretHits) > 0 {
		out = append(out, CheckResult{
			ID:       "trust.secrets",
			Category: "trust",
			Title:    "Documentation secret hygiene scan",
			Status:   StatusFail,
			Details:  "Potential secret pattern found in: " + strings.Join(secretHits, ", "),
			Action:   "Inspect and remove any credential material immediately.",
		})
	} else {
		out = append(out, CheckResult{
			ID:       "trust.secrets",
			Category: "trust",
			Title:    "Documentation secret hygiene scan",
			Status:   StatusPass,
			Details:  "No private keys, GitHub tokens, or AWS access keys found in documentation or metadata files.",
		})
	}

	return out
}

func checkPackaging(repoDir string) []CheckResult {
	required := []string{
		"packaging/README.md",
		"packaging/scoop/microcompute.json",
		"packaging/winget/WillcolsonRx.MicroCompute/WillcolsonRx.MicroCompute.yaml",
		"packaging/homebrew/Formula/microcompute.rb",
		"packaging/aur/microcompute-bin/PKGBUILD",
		"scripts/build-macos-pkg.sh",
		".goreleaser.yaml",
	}
	var missing []string
	for _, rel := range required {
		if _, err := os.Stat(filepath.Join(repoDir, filepath.FromSlash(rel))); err != nil {
			missing = append(missing, rel)
		}
	}
	if len(missing) > 0 {
		return []CheckResult{{
			ID:       "packaging.manifests",
			Category: "distribution",
			Title:    "Cross-OS packaging & manifests",
			Status:   StatusFail,
			Details:  "Missing packaging definitions: " + strings.Join(missing, ", "),
			Action:   "Provide Windows (Winget/Scoop), macOS (Homebrew/.pkg script), and Linux (.goreleaser nfpms + AUR) packaging files.",
		}}
	}
	return []CheckResult{{
		ID:       "packaging.manifests",
		Category: "distribution",
		Title:    "Cross-OS packaging & manifests",
		Status:   StatusPass,
		Details:  fmt.Sprintf("All %d cross-platform OS packaging configs & manifests verified (Windows, macOS, Linux).", len(required)),
	}}
}

func checkGitHubAPI(ctx context.Context, opts Options) ([]CheckResult, []QueryResult) {
	var checks []CheckResult
	repoURL := strings.TrimRight(opts.APIBaseURL, "/") + "/repos/" + opts.Repository
	var repoData githubRepoResponse
	httpCode, err := getGitHubJSON(ctx, opts.HTTPClient, repoURL, &repoData)
	if err != nil || httpCode != http.StatusOK {
		reason := fmt.Sprintf("HTTP %d", httpCode)
		if err != nil {
			reason = err.Error()
		}
		checks = append(checks, CheckResult{
			ID:       "api.live_metadata",
			Category: "github-api",
			Title:    "GitHub live metadata check",
			Status:   StatusUnavailable,
			Details:  "GitHub API unavailable or rate-limited (" + reason + "); skipping remote assertions cleanly.",
		})
		return checks, nil
	}

	if len(repoData.Topics) >= 12 && repoData.Homepage != "" && repoData.HasPages {
		checks = append(checks, CheckResult{
			ID:       "api.live_metadata",
			Category: "github-api",
			Title:    "GitHub About / Topics / Homepage / Pages",
			Status:   StatusPass,
			Details:  fmt.Sprintf("%d topics set, homepage=%s, Pages enabled.", len(repoData.Topics), repoData.Homepage),
		})
	} else {
		var gaps []string
		if len(repoData.Topics) < 12 {
			gaps = append(gaps, fmt.Sprintf("only %d/20 topics configured", len(repoData.Topics)))
		}
		if repoData.Homepage == "" {
			gaps = append(gaps, "homepage URL is empty")
		}
		if !repoData.HasPages {
			gaps = append(gaps, "GitHub Pages not enabled")
		}
		if repoData.License != nil && repoData.License.SPDXID == "NOASSERTION" {
			gaps = append(gaps, "GitHub SPDX license is NOASSERTION")
		}
		checks = append(checks, CheckResult{
			ID:       "api.live_metadata",
			Category: "github-api",
			Title:    "GitHub About / Topics / Homepage / Pages",
			Status:   StatusWarn,
			Details:  strings.Join(gaps, "; "),
			Action:   "Update GitHub Repository Settings (topics up to 20, homepage https://willcolsonrx.github.io/microcompute/, enable GitHub Pages).",
		})
	}

	queries := []struct {
		Label    string
		Category string
		Query    string
	}{
		{"topic-offload-go", "zero-star", "topic:compute-offloading language:Go"},
		{"topic-offload-tailscale", "zero-star", "topic:compute-offloading topic:tailscale"},
		{"readme-cost-aware-ssh", "zero-star", `"cost-aware" "SSH" in:readme language:Go`},
		{"pop-filter-homelab-25", "popularity-filtered", `stars:>25 topic:homelab "SSH" language:Go`},
		{"pop-filter-distributed-100", "popularity-filtered", `stars:>100 topic:distributed-computing "SSH" language:Go`},
	}

	var qResults []QueryResult
	for idx, q := range queries {
		if idx > 0 && opts.QueryDelay > 0 {
			select {
			case <-ctx.Done():
				return checks, qResults
			case <-time.After(opts.QueryDelay):
			}
		}
		searchURL := strings.TrimRight(opts.APIBaseURL, "/") + "/search/repositories?per_page=10&q=" + url.QueryEscape(q.Query)
		var sr githubSearchResponse
		code, qErr := getGitHubJSON(ctx, opts.HTTPClient, searchURL, &sr)
		if qErr != nil || code == http.StatusForbidden || code == http.StatusTooManyRequests || code == 0 {
			msg := fmt.Sprintf("HTTP %d", code)
			if qErr != nil {
				msg = qErr.Error()
			}
			qResults = append(qResults, QueryResult{
				Label:      q.Label,
				Category:   q.Category,
				Query:      q.Query,
				Status:     StatusUnavailable,
				HTTPStatus: code,
				Details:    "GitHub Search API unavailable/rate-limited: " + msg,
			})
			continue
		}
		if code != http.StatusOK {
			qResults = append(qResults, QueryResult{
				Label:      q.Label,
				Category:   q.Category,
				Query:      q.Query,
				Status:     StatusFail,
				HTTPStatus: code,
				Details:    fmt.Sprintf("Unexpected GitHub Search API status HTTP %d", code),
			})
			continue
		}
		rank := 0
		for i, item := range sr.Items {
			if strings.EqualFold(item.FullName, opts.Repository) {
				rank = i + 1
				break
			}
		}
		st := StatusFail
		detail := fmt.Sprintf("Repository not in top 10 of %d results.", sr.TotalCount)
		if rank > 0 {
			st = StatusPass
			detail = fmt.Sprintf("Matched at rank #%d out of %d results.", rank, sr.TotalCount)
		} else if q.Category == "popularity-filtered" {
			st = StatusWarn
			detail = fmt.Sprintf("Below star filter threshold (%d total repos); natural star adoption required.", sr.TotalCount)
		}
		qResults = append(qResults, QueryResult{
			Label:       q.Label,
			Category:    q.Category,
			Query:       q.Query,
			Status:      st,
			HTTPStatus:  code,
			TotalCount:  sr.TotalCount,
			MatchedRank: rank,
			Details:     detail,
		})
	}

	return checks, qResults
}

func getGitHubJSON(ctx context.Context, client *http.Client, targetURL string, out any) (int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "microcompute-discovery-audit")
	if tok := os.Getenv("GITHUB_TOKEN"); tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return resp.StatusCode, err
	}
	if resp.StatusCode != http.StatusOK {
		return resp.StatusCode, errors.New(strings.TrimSpace(string(body)))
	}
	if err := json.Unmarshal(body, out); err != nil {
		return resp.StatusCode, err
	}
	return resp.StatusCode, nil
}
