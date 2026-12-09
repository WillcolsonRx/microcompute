package transfer

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestResolveInputsAndOutputsValidation(t *testing.T) {
	base := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(base, "sub"), 0755))
	require.NoError(t, os.WriteFile(filepath.Join(base, "sub", "clip.mp4"), []byte("1234567890"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(base, ".env"), []byte("SECRET=1"), 0600))

	inputs, total, err := ResolveInputs(base, []string{"sub/clip.mp4"}, false)
	require.NoError(t, err)
	require.Len(t, inputs, 1)
	assert.Equal(t, int64(10), total)
	assert.Equal(t, "sub/clip.mp4", inputs[0].RelPOSIX)

	// Directory input sizes summed recursively
	dirInputs, dirTotal, err := ResolveInputs(base, []string{"sub"}, false)
	require.NoError(t, err)
	require.Len(t, dirInputs, 1)
	assert.True(t, dirInputs[0].IsDir)
	assert.Equal(t, int64(10), dirTotal)

	// Rejects sensitive file unless allowSensitive=true
	_, _, err = ResolveInputs(base, []string{".env"}, false)
	assert.Error(t, err)

	_, _, err = ResolveInputs(base, []string{".env"}, true)
	assert.NoError(t, err)

	// Rejects traversal on inputs and outputs
	_, _, err = ResolveInputs(base, []string{"../etc/passwd"}, false)
	assert.Error(t, err)

	_, err = ResolveOutputs(base, []string{"../../evil.txt"})
	assert.Error(t, err)

	outs, err := ResolveOutputs(base, []string{"out/result.mp4"})
	require.NoError(t, err)
	require.Len(t, outs, 1)
	assert.Equal(t, "out/result.mp4", outs[0].RelPOSIX)
}
