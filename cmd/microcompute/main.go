package main

import (
	"os"

	"github.com/WillcolsonRx/microcompute/internal/cli"
)

var (
	version = "0.1.0-dev"
	commit  = "none"
	date    = "unknown"
)

func main() {
	cli.SetVersionInfo(version, commit, date)
	os.Exit(cli.Execute())
}
