//go:build !embed_payload

package main

import (
	"os"
	"path/filepath"
)

// When built without -tags embed_payload (e.g. `go test` or `go run`),
// look for an adjacent microcompute.exe or dist/microcompute.exe.
var embeddedPayload = loadFallbackPayload()

func loadFallbackPayload() []byte {
	exe, err := os.Executable()
	if err == nil {
		if b, err := os.ReadFile(filepath.Join(filepath.Dir(exe), "microcompute.exe")); err == nil {
			return b
		}
	}
	if b, err := os.ReadFile(filepath.Join("dist", "microcompute.exe")); err == nil {
		return b
	}
	return nil
}
