package config

import (
	"testing"

	"yanta/internal/testenv"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConfig_Get_ReturnsIsolatedCopy(t *testing.T) {
	tempDir := t.TempDir()
	cleanup := testenv.SetTestHome(t, tempDir)
	defer cleanup()

	instance = nil
	instanceOnce = newOnce()

	require.NoError(t, Init())
	require.NoError(t, SetLogLevel("debug"))

	cfg := Get()
	cfg.LogLevel = "mutated"
	cfg.GitSync.Enabled = true

	assert.Equal(t, "debug", GetLogLevel(), "Get() must hand out a copy, not the shared instance")
	assert.False(t, Get().GitSync.Enabled, "mutations to a returned config must not leak")
}