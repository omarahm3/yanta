package config

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"yanta/internal/testenv"
)

func TestGetAppRootDirectory_RefusesRealHomeUnderGoTest(t *testing.T) {
	t.Setenv("YANTA_HOME", "")
	t.Setenv(testenv.IsolatedEnvVar, "")

	_, err := getAppRootDirectory()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "testenv.SetTestHome")
}

func TestGetAppRootDirectory_IsolatedHome(t *testing.T) {
	dir := t.TempDir()
	testenv.SetTestHome(t, dir)

	root, err := getAppRootDirectory()
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(dir, ".yanta"), root)
}
