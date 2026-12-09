//go:build !windows

package installer

import "fmt"

// WindowsEnvStore is unavailable on non-Windows hosts; tests use in-memory stores.
type WindowsEnvStore struct{}

func (WindowsEnvStore) GetPath(Scope) (string, error) { return "", fmt.Errorf("windows only") }
func (WindowsEnvStore) SetPath(Scope, string) error   { return fmt.Errorf("windows only") }
func (WindowsEnvStore) BroadcastEnvChange()           {}
func (WindowsEnvStore) WriteUninstallEntry(Scope, UninstallMeta) error {
	return fmt.Errorf("windows only")
}
func (WindowsEnvStore) ReadUninstallEntry(Scope) (UninstallMeta, bool, error) {
	return UninstallMeta{}, false, nil
}
func (WindowsEnvStore) DeleteUninstallEntry(Scope) error { return nil }
