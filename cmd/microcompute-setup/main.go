package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/WillcolsonRx/microcompute/internal/installer"
)

var (
	version = "0.1.0"
)

func main() {
	var (
		uninstall  bool
		silent     bool
		scopeFlag  string
		dirFlag    string
		previewDir string
	)
	flag.BoolVar(&uninstall, "uninstall", false, "Uninstall MicroCompute")
	flag.BoolVar(&silent, "silent", false, "Run silently without GUI")
	flag.BoolVar(&silent, "S", false, "Run silently without GUI (alias)")
	flag.StringVar(&scopeFlag, "scope", "user", "Install scope: user or machine")
	flag.StringVar(&dirFlag, "dir", "", "Installation directory override")
	flag.StringVar(&previewDir, "preview-dir", "", "Render all wizard screens as PNGs to directory and exit")
	flag.Parse()

	scope := installer.ScopeUser
	if strings.EqualFold(scopeFlag, "machine") {
		scope = installer.ScopeMachine
	}

	opts := installer.Options{
		Version:        version,
		Scope:          scope,
		InstallDir:     dirFlag,
		AddToPath:      true,
		CreateShortcut: true,
		RunInitAutoAdd: true,
		InstallPSComp:  true,
		PayloadBinary:  embeddedPayload,
	}
	if exe, err := os.Executable(); err == nil {
		opts.SelfBinaryPath = exe
	}

	if previewDir != "" {
		if err := runPreviewCapture(opts, previewDir); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}

	if silent {
		store := installer.WindowsEnvStore{}
		if uninstall {
			if err := installer.Uninstall(context.Background(), opts, store, func(ev installer.ProgressEvent) {
				fmt.Printf("[%3d%%] %s\n", ev.Percent, ev.Message)
			}); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			return
		}
		res, err := installer.Install(context.Background(), opts, store, func(ev installer.ProgressEvent) {
			fmt.Printf("[%3d%%] %s\n", ev.Percent, ev.Message)
		})
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Printf("Installed MicroCompute to %s\n", res.BinaryPath)
		return
	}

	if err := runGUI(opts, uninstall); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
