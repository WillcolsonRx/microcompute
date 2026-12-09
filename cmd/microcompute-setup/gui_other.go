//go:build !windows

package main

import (
	"fmt"

	"github.com/WillcolsonRx/microcompute/internal/installer"
)

func runGUI(_ installer.Options, _ bool) error {
	return fmt.Errorf("the Windows GUI setup wizard only runs on Windows")
}

func runPreviewCapture(_ installer.Options, _ string) error {
	return fmt.Errorf("preview capture only runs on Windows")
}
