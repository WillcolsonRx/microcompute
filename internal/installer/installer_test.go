package installer

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type memEnvStore struct {
	paths       map[Scope]string
	uninstall   map[Scope]UninstallMeta
	broadcasted int
}

func newMemEnvStore() *memEnvStore {
	return &memEnvStore{
		paths:     make(map[Scope]string),
		uninstall: make(map[Scope]UninstallMeta),
	}
}

func (m *memEnvStore) GetPath(s Scope) (string, error) { return m.paths[s], nil }
func (m *memEnvStore) SetPath(s Scope, v string) error { m.paths[s] = v; return nil }
func (m *memEnvStore) BroadcastEnvChange()             { m.broadcasted++ }
func (m *memEnvStore) WriteUninstallEntry(s Scope, meta UninstallMeta) error {
	m.uninstall[s] = meta
	return nil
}
func (m *memEnvStore) ReadUninstallEntry(s Scope) (UninstallMeta, bool, error) {
	v, ok := m.uninstall[s]
	return v, ok, nil
}
func (m *memEnvStore) DeleteUninstallEntry(s Scope) error {
	delete(m.uninstall, s)
	return nil
}

func TestPathEntryAppendAndRemove(t *testing.T) {
	existing := `C:\Windows\System32;%USERPROFILE%\bin`
	updated, changed := AppendPathEntry(existing, `C:\Users\Test\Programs\MicroCompute`)
	assert.True(t, changed)
	assert.Contains(t, updated, `%USERPROFILE%\bin`)
	assert.Contains(t, updated, `MicroCompute`)

	// Deduplicates case-insensitively with trailing slash
	again, changed2 := AppendPathEntry(updated, `c:\users\test\programs\microcompute\`)
	assert.False(t, changed2)
	assert.Equal(t, updated, again)

	removed, remChanged := RemovePathEntry(updated, `C:\Users\Test\Programs\MicroCompute`)
	assert.True(t, remChanged)
	assert.Equal(t, existing, removed)
}

func TestInstallAndUninstallLifecycle(t *testing.T) {
	installDir := filepath.Join(t.TempDir(), "MicroCompute")
	store := newMemEnvStore()
	store.paths[ScopeUser] = `C:\Tools`

	fakeExe := []byte("MZ-fake-binary-payload")
	var events []ProgressEvent
	res, err := Install(context.Background(), Options{
		Version:        "0.1.0",
		Scope:          ScopeUser,
		InstallDir:     installDir,
		AddToPath:      true,
		CreateShortcut: false,
		PayloadBinary:  fakeExe,
	}, store, func(ev ProgressEvent) {
		events = append(events, ev)
	})
	require.NoError(t, err)
	assert.True(t, res.PathUpdated)
	assert.Equal(t, 1, store.broadcasted)
	assert.Contains(t, store.paths[ScopeUser], installDir)
	assert.NotEmpty(t, events)
	assert.Equal(t, 100, events[len(events)-1].Percent)

	installedBytes, err := os.ReadFile(res.BinaryPath)
	require.NoError(t, err)
	assert.Equal(t, fakeExe, installedBytes)

	meta, ok, err := store.ReadUninstallEntry(ScopeUser)
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, "MicroCompute", meta.DisplayName)
	assert.Equal(t, installDir, meta.InstallLocation)

	// Uninstall cleans up binary, PATH, and registry entry
	require.NoError(t, Uninstall(context.Background(), Options{
		Scope:      ScopeUser,
		InstallDir: installDir,
	}, store, nil))
	assert.Equal(t, `C:\Tools`, store.paths[ScopeUser])
	_, ok, _ = store.ReadUninstallEntry(ScopeUser)
	assert.False(t, ok)
	_, err = os.Stat(res.BinaryPath)
	assert.True(t, os.IsNotExist(err))
}

func TestGenerateAppICO(t *testing.T) {
	ico := GenerateAppICO()
	require.Greater(t, len(ico), 100)
	// ICO header: 00 00 01 00 01 00
	assert.Equal(t, []byte{0, 0, 1, 0, 1, 0}, ico[:6])
}
