package config

import (
	"testing"

	"yanta/internal/testenv"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConfig_Get_ReturnsIsolatedCopy(t *testing.T) {
	tempDir := t.TempDir()
	testenv.SetTestHome(t, tempDir)

	instance = nil
	instanceOnce = newOnce()

	require.NoError(t, Init())
	require.NoError(t, SetLogLevel("debug"))
	require.NoError(t, SetHotkeyConfig(HotkeyConfig{QuickCaptureModifiers: []string{"Ctrl", "Shift"}, QuickCaptureKey: "N"}))
	require.NoError(t, SetPreferencesOverrides(PreferencesOverrides{
		Shortcuts: PreferencesShortcutsOverrides{Global: map[string]string{"a": "b"}},
		Plugins:   map[string]PreferencesPluginConfig{"p": {"k": "v"}},
	}))

	cfg := Get()
	cfg.LogLevel = "mutated"
	cfg.GitSync.Enabled = true
	cfg.Hotkey.QuickCaptureModifiers[0] = "Alt"
	cfg.Preferences.Shortcuts.Global["a"] = "x"
	delete(cfg.Preferences.Plugins, "p")
	Get().Preferences.Plugins["p"]["k"] = "y"

	fresh := Get()
	assert.Equal(t, "debug", GetLogLevel(), "Get() must hand out a copy, not the shared instance")
	assert.False(t, fresh.GitSync.Enabled, "mutations to a returned config must not leak")
	assert.Equal(t, []string{"Ctrl", "Shift"}, fresh.Hotkey.QuickCaptureModifiers)
	assert.Equal(t, "b", fresh.Preferences.Shortcuts.Global["a"])
	assert.Equal(t, PreferencesPluginConfig{"k": "v"}, fresh.Preferences.Plugins["p"])
}

func TestConfig_GetPreferencesOverrides_IsolatesPluginsMap(t *testing.T) {
	testenv.SetTestHome(t, t.TempDir())

	instance = nil
	instanceOnce = newOnce()

	require.NoError(t, Init())
	require.NoError(t, SetPreferencesOverrides(PreferencesOverrides{
		Plugins: map[string]PreferencesPluginConfig{"a": {"k": "v"}},
	}))

	p := GetPreferencesOverrides()
	p.Plugins["b"] = PreferencesPluginConfig{}
	delete(p.Plugins, "a")

	plugins := GetPreferencesOverrides().Plugins
	assert.Contains(t, plugins, "a")
	assert.NotContains(t, plugins, "b")
}
