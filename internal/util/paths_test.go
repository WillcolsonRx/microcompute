package util

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidateDeviceName(t *testing.T) {
	assert.NoError(t, ValidateDeviceName("desktop"))
	assert.NoError(t, ValidateDeviceName("mac-studio_01.lan"))
	assert.Error(t, ValidateDeviceName(""))
	assert.Error(t, ValidateDeviceName("../bad"))
	assert.Error(t, ValidateDeviceName("bad name"))
	assert.Error(t, ValidateDeviceName("local"))
	assert.Error(t, ValidateDeviceName("all"))
}

func TestValidateDeclaredPath(t *testing.T) {
	base := t.TempDir()
	sub := filepath.Join(base, "data")
	require.NoError(t, os.MkdirAll(sub, 0755))
	file := filepath.Join(sub, "input.mp4")
	require.NoError(t, os.WriteFile(file, []byte("ok"), 0644))

	abs, rel, err := ValidateDeclaredPath(base, "data/input.mp4")
	require.NoError(t, err)
	assert.Equal(t, file, abs)
	assert.Equal(t, "data/input.mp4", rel)

	_, _, err = ValidateDeclaredPath(base, "../outside.txt")
	assert.Error(t, err)

	_, _, err = ValidateDeclaredPath(base, filepath.Join(filepath.Dir(base), "escape.txt"))
	assert.Error(t, err)

	_, _, err = ValidateDeclaredPath(base, ".")
	assert.Error(t, err)

	_, _, err = ValidateDeclaredPath(base, "bad\x00path")
	assert.Error(t, err)
}

func TestIsSensitivePath(t *testing.T) {
	yes, _ := IsSensitivePath(".env")
	assert.True(t, yes)
	yes, _ = IsSensitivePath("keys/id_ed25519")
	assert.True(t, yes)
	yes, _ = IsSensitivePath("certs/server.pem")
	assert.True(t, yes)
	yes, _ = IsSensitivePath(".aws/credentials")
	assert.True(t, yes)

	no, _ := IsSensitivePath("videos/sample.mp4")
	assert.False(t, no)
}

func TestRedactSecrets(t *testing.T) {
	raw := "Authorization: Bearer abc.def.123 API_KEY=supersecret123"
	redacted := RedactSecrets(raw)
	assert.NotContains(t, redacted, "abc.def.123")
	assert.NotContains(t, redacted, "supersecret123")
	assert.Contains(t, redacted, "[REDACTED]")

	pem := "-----BEGIN OPENSSH PRIVATE KEY-----\nabc\n-----END OPENSSH PRIVATE KEY-----"
	assert.Equal(t, "[REDACTED PRIVATE KEY]", RedactSecrets(pem))
}
