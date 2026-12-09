package discovery

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestRunOfflineOnRepoFixture(t *testing.T) {
	dir := t.TempDir()
	mustWrite := func(rel, content string) {
		t.Helper()
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	mustWrite("README.md", "# MicroCompute\n\n## Quick Start\n\nInstall via go.\n\nSee [media](media/README.md).\n\n## Security\n\nStrict known_hosts.\n\n## License\n\nMIT.\n")
	mustWrite("LICENSE", "MIT License\n\nCopyright (c) 2026 MicroCompute Contributors\n")
	mustWrite("CITATION.cff", "cff-version: 1.2.0\nrepository-code: https://github.com/WillcolsonRx/microcompute\n")
	mustWrite("microcompute.metadata.json", `{"name":"MicroCompute","tagline":"Pool","canonical_repository":"https://github.com/WillcolsonRx/microcompute","license":"MIT","keywords":["golang","ssh"],"cli_commands":["run"],"media_assets":{"logo":"media/logo.svg"}}`)
	mustWrite("media/README.md", "# Media\n")
	mustWrite("media/project-summary.md", "# Summary\n")
	mustWrite("media/press-kit.md", "# Press\n")
	mustWrite("media/captions.md", "# Captions\n")
	mustWrite("media/logo.svg", "<svg></svg>")
	mustWrite("media/social-preview.png", "pngbytes")
	mustWrite("media/vertical-promo.png", "pngbytes")
	mustWrite("media/demos/demo.gif", "gifbytes")
	mustWrite("docs/index.html", `<meta name="description" content="x"><link rel="canonical" href="y"><meta property="og:title" content="z"><script type="application/ld+json">{}</script>`)
	mustWrite("docs/sitemap.xml", "<urlset/>")
	mustWrite("docs/robots.txt", "User-agent: *\n")
	mustWrite("docs/llms.txt", "# MicroCompute\n")
	mustWrite("packaging/README.md", "# Packages\n")
	mustWrite("packaging/scoop/microcompute.json", "{}")
	mustWrite("packaging/winget/WillcolsonRx.MicroCompute/WillcolsonRx.MicroCompute.yaml", "PackageIdentifier: WillcolsonRx.MicroCompute\n")
	mustWrite("packaging/homebrew/Formula/microcompute.rb", "class Microcompute < Formula\nend\n")
	mustWrite("packaging/aur/microcompute-bin/PKGBUILD", "pkgname=microcompute-bin\n")
	mustWrite("scripts/build-macos-pkg.sh", "#!/usr/bin/env bash\n")
	mustWrite(".goreleaser.yaml", "version: 2\n")

	rep, err := Run(context.Background(), Options{RepoDir: dir, LiveAPI: false})
	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}
	if rep.Summary.Fail != 0 {
		t.Fatalf("expected 0 fails, got %d (%+v)", rep.Summary.Fail, rep.Checks)
	}
	if rep.Summary.Unavailable != 1 {
		t.Fatalf("expected 1 unavailable live check when LiveAPI=false, got %d", rep.Summary.Unavailable)
	}
}

func TestRunBrokenLinkAndMissingFile(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "README.md"), []byte("# Quick Start\nInstall Security License [bad](missing.png)"), 0o644)

	rep, err := Run(context.Background(), Options{RepoDir: dir, LiveAPI: false})
	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}
	if rep.Summary.Fail == 0 {
		t.Fatalf("expected failures for broken README link and missing files")
	}
}

func TestRunLiveAPISearchDistinguishesRateLimitFromMismatch(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "README.md"), []byte("# Quick Start\nInstall Security License"), 0o644)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/WillcolsonRx/microcompute":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"full_name":        "WillcolsonRx/microcompute",
				"description":      "Cost-aware SSH compute pool",
				"homepage":         "https://willcolsonrx.github.io/microcompute/",
				"has_pages":        true,
				"topics":           []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k", "l"},
				"stargazers_count": 0,
			})
		case "/search/repositories":
			q := r.URL.Query().Get("q")
			if q == `topic:compute-offloading language:Go` {
				_ = json.NewEncoder(w).Encode(map[string]any{
					"total_count": 1,
					"items":       []map[string]any{{"full_name": "WillcolsonRx/microcompute"}},
				})
				return
			}
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"message":"rate limit"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	rep, err := Run(context.Background(), Options{
		RepoDir:    dir,
		Repository: "WillcolsonRx/microcompute",
		LiveAPI:    true,
		APIBaseURL: srv.URL,
	})
	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}
	if len(rep.SearchSimulation) == 0 {
		t.Fatalf("expected SearchSimulation entries")
	}
	if rep.SearchSimulation[0].Status != StatusPass || rep.SearchSimulation[0].MatchedRank != 1 {
		t.Fatalf("expected first search query to pass at rank 1, got %+v", rep.SearchSimulation[0])
	}
	if rep.SearchSimulation[1].Status != StatusUnavailable {
		t.Fatalf("expected HTTP 403 rate limit to report StatusUnavailable, got %+v", rep.SearchSimulation[1])
	}
}
