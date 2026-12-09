package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/WillcolsonRx/microcompute/internal/discovery"
)

func main() {
	var (
		repoDir    string
		repository string
		liveAPI    bool
		asJSON     bool
		outPath    string
	)
	flag.StringVar(&repoDir, "repo-dir", ".", "Path to the MicroCompute repository root")
	flag.StringVar(&repository, "repo", "WillcolsonRx/microcompute", "GitHub owner/name to evaluate")
	flag.BoolVar(&liveAPI, "live-api", false, "Run read-only public GitHub API metadata and search queries")
	flag.BoolVar(&asJSON, "json", false, "Output report as formatted JSON")
	flag.StringVar(&outPath, "out", "", "Optional file path to write the JSON report")
	flag.Parse()

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	report, err := discovery.Run(ctx, discovery.Options{
		RepoDir:    repoDir,
		Repository: repository,
		LiveAPI:    liveAPI,
		QueryDelay: 1200 * time.Millisecond,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "discovery audit error: %v\n", err)
		os.Exit(1)
	}

	if outPath != "" {
		b, mErr := json.MarshalIndent(report, "", "  ")
		if mErr != nil {
			fmt.Fprintf(os.Stderr, "marshal error: %v\n", mErr)
			os.Exit(1)
		}
		if wErr := os.WriteFile(outPath, append(b, '\n'), 0o644); wErr != nil {
			fmt.Fprintf(os.Stderr, "write out file error: %v\n", wErr)
			os.Exit(1)
		}
	}

	if asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(report)
	} else {
		fmt.Printf("MicroCompute Discovery Audit (%s)\n", report.Repository)
		fmt.Printf("Readiness Score: %d%% | pass=%d warn=%d fail=%d unavailable=%d\n\n",
			report.Summary.ReadinessScorePct,
			report.Summary.Pass, report.Summary.Warn, report.Summary.Fail, report.Summary.Unavailable)
		for _, c := range report.Checks {
			fmt.Printf("[%-11s] %-22s %s\n", c.Status, c.ID, c.Details)
			if c.Action != "" {
				fmt.Printf("              -> Action: %s\n", c.Action)
			}
		}
		if len(report.SearchSimulation) > 0 {
			fmt.Println("\nSearch Query Diagnostics:")
			for _, q := range report.SearchSimulation {
				fmt.Printf("[%-11s] %-26s (%s) %s\n", q.Status, q.Label, q.Category, q.Details)
			}
		}
	}

	if report.Summary.Fail > 0 {
		os.Exit(2)
	}
}
