package config

import (
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"yanta/internal/testenv"

	"github.com/BurntSushi/toml"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConfig_GitSync(t *testing.T) {
	tempDir := t.TempDir()
	testenv.SetTestHome(t, tempDir)

	instance = nil
	instanceOnce = newOnce()

	err := Init()
	require.NoError(t, err)

	t.Run("default git sync config", func(t *testing.T) {
		cfg := Get()
		assert.NotNil(t, cfg)
		assert.False(t, cfg.GitSync.Enabled)
		assert.False(t, cfg.GitSync.AutoCommit)
		assert.False(t, cfg.GitSync.AutoPush)
	})

	t.Run("set git sync config", func(t *testing.T) {
		gitCfg := GitSyncConfig{
			Enabled:    true,
			AutoCommit: true,
			AutoPush:   false,
		}

		err := SetGitSyncConfig(gitCfg)
		require.NoError(t, err)

		cfg := GetGitSyncConfig()
		assert.True(t, cfg.Enabled)
		assert.True(t, cfg.AutoCommit)
		assert.False(t, cfg.AutoPush)
	})

	t.Run("persist git sync config", func(t *testing.T) {
		instance = nil
		instanceOnce = newOnce()

		err := Init()
		require.NoError(t, err)

		cfg := GetGitSyncConfig()
		assert.True(t, cfg.Enabled)
		assert.True(t, cfg.AutoCommit)
	})

	t.Run("commit interval zero means manual-only mode", func(t *testing.T) {
		// When CommitInterval is 0, it means manual-only mode (no auto-commits)
		// This should be preserved, not overridden to a default
		gitCfg := GitSyncConfig{
			Enabled:        true,
			AutoCommit:     true,
			CommitInterval: 0, // Manual only
		}

		err := SetGitSyncConfig(gitCfg)
		require.NoError(t, err)

		cfg := GetGitSyncConfig()
		assert.Equal(t, 0, cfg.CommitInterval, "CommitInterval=0 should be preserved for manual-only mode")
	})

	t.Run("commit interval is preserved when set", func(t *testing.T) {
		gitCfg := GitSyncConfig{
			Enabled:        true,
			AutoCommit:     true,
			CommitInterval: 30, // 30 minutes
		}

		err := SetGitSyncConfig(gitCfg)
		require.NoError(t, err)

		cfg := GetGitSyncConfig()
		assert.Equal(t, 30, cfg.CommitInterval)
	})

	t.Run("rejects option-like branch", func(t *testing.T) {
		err := SetGitSyncConfig(GitSyncConfig{Enabled: true, Branch: "--force"})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "must not start with '-'")
		assert.Equal(t, 30, GetGitSyncConfig().CommitInterval, "rejected config must not be stored")
	})
}

func TestConfig_DataDirectory(t *testing.T) {
	tempDir := t.TempDir()
	testenv.SetTestHome(t, tempDir)

	instance = nil
	instanceOnce = newOnce()

	err := Init()
	require.NoError(t, err)

	t.Run("default data directory", func(t *testing.T) {
		dataDir := GetDataDirectory()
		expectedDefault := filepath.Join(tempDir, ".yanta")
		assert.Equal(t, expectedDefault, dataDir)
	})

	t.Run("set custom data directory", func(t *testing.T) {
		customDir := filepath.Join(tempDir, "custom-yanta")
		err := SetDataDirectory(customDir)
		require.NoError(t, err)

		dataDir := GetDataDirectory()
		assert.Equal(t, customDir, dataDir)
	})

	t.Run("persist data directory", func(t *testing.T) {
		instance = nil
		instanceOnce = newOnce()

		err := Init()
		require.NoError(t, err)

		dataDir := GetDataDirectory()
		customDir := filepath.Join(tempDir, "custom-yanta")
		assert.Equal(t, customDir, dataDir)
	})
}

func TestConfig_DataDirectory_EnvVar(t *testing.T) {
	tempDir := t.TempDir()
	testenv.SetTestHome(t, tempDir)

	t.Run("env var overrides config file setting", func(t *testing.T) {
		instance = nil
		instanceOnce = newOnce()

		err := Init()
		require.NoError(t, err)

		// Set a custom data directory in config
		configDir := filepath.Join(tempDir, "config-dir")
		err = SetDataDirectory(configDir)
		require.NoError(t, err)

		// Verify config is set
		assert.Equal(t, configDir, GetDataDirectory())

		// Now set env var - it should take priority
		envDir := filepath.Join(tempDir, "env-dir")
		testenv.SetTestAppHome(t, envDir)

		dataDir := GetDataDirectory()
		assert.Equal(t, envDir, dataDir, "YANTA_HOME env var should override config file setting")
	})

	t.Run("empty env var falls back to config", func(t *testing.T) {
		instance = nil
		instanceOnce = newOnce()

		err := Init()
		require.NoError(t, err)

		// Set a custom data directory in config
		configDir := filepath.Join(tempDir, "config-dir-2")
		err = SetDataDirectory(configDir)
		require.NoError(t, err)

		// Ensure YANTA_HOME is not set
		testenv.SetTestAppHome(t, "")

		dataDir := GetDataDirectory()
		assert.Equal(t, configDir, dataDir, "Empty env var should fall back to config file setting")
	})

	t.Run("empty config falls back to default", func(t *testing.T) {
		instance = nil
		instanceOnce = newOnce()

		err := Init()
		require.NoError(t, err)

		// Clear the data directory in config
		err = SetDataDirectory("")
		require.NoError(t, err)

		dataDir := GetDataDirectory()
		expectedDefault := filepath.Join(tempDir, ".yanta")
		assert.Equal(t, expectedDefault, dataDir, "Empty config should fall back to default ~/.yanta")
	})
}

func TestConfig_AppRootDirectory(t *testing.T) {
	tempDir := t.TempDir()
	testenv.SetTestHome(t, tempDir)
	oldHomeDir := os.Getenv("YANTA_HOME")
	_ = os.Unsetenv("YANTA_HOME")
	t.Cleanup(func() {
		if oldHomeDir == "" {
			_ = os.Unsetenv("YANTA_HOME")
		} else {
			_ = os.Setenv("YANTA_HOME", oldHomeDir)
		}
	})

	t.Run("default app root directory", func(t *testing.T) {
		root := GetAppRootDirectory()
		assert.Equal(t, filepath.Join(tempDir, ".yanta"), root)
	})

	t.Run("app root follows YANTA_HOME when set", func(t *testing.T) {
		envDir := filepath.Join(tempDir, "isolated-dev")
		testenv.SetTestAppHome(t, envDir)

		root := GetAppRootDirectory()
		assert.Equal(t, envDir, root)
	})
}

func TestConfig_ExistingFields(t *testing.T) {
	tempDir := t.TempDir()
	testenv.SetTestHome(t, tempDir)

	instance = nil
	instanceOnce = newOnce()

	err := Init()
	require.NoError(t, err)

	t.Run("log level", func(t *testing.T) {
		err := SetLogLevel("debug")
		require.NoError(t, err)

		level := GetLogLevel()
		assert.Equal(t, "debug", level)
	})

	t.Run("invalid log level", func(t *testing.T) {
		err := SetLogLevel("invalid")
		assert.Error(t, err)
	})
}

func TestConfig_LogLevelEnvNotPersisted(t *testing.T) {
	testenv.SetTestHome(t, t.TempDir())
	t.Setenv("YANTA_LOG_LEVEL", "TRACE")

	instance = nil
	instanceOnce = newOnce()

	require.NoError(t, Init())
	assert.Equal(t, "trace", GetLogLevel())
	require.NoError(t, SetSidebarVisible(false))

	t.Setenv("YANTA_LOG_LEVEL", "")
	ResetForTesting()
	require.NoError(t, Init())
	assert.Equal(t, "info", GetLogLevel())

	t.Run("invalid env level fails init", func(t *testing.T) {
		t.Setenv("YANTA_LOG_LEVEL", "verbose")
		ResetForTesting()
		assert.ErrorContains(t, Init(), "YANTA_LOG_LEVEL")
	})

	t.Run("invalid file level fails init", func(t *testing.T) {
		configPath, err := getConfigPath()
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(configPath, []byte("log_level = \"verbose\"\n"), 0644))
		ResetForTesting()
		assert.ErrorContains(t, Init(), "log_level")
	})
}

func TestConfig_SidebarVisible(t *testing.T) {
	tempDir := t.TempDir()
	testenv.SetTestHome(t, tempDir)

	instance = nil
	instanceOnce = newOnce()

	err := Init()
	require.NoError(t, err)

	t.Run("default sidebar visible is true", func(t *testing.T) {
		cfg := Get()
		assert.NotNil(t, cfg)
		assert.True(t, cfg.SidebarVisible, "SidebarVisible should default to true")
		assert.True(t, GetSidebarVisible(), "GetSidebarVisible should return true by default")
	})

	t.Run("set sidebar visible to true", func(t *testing.T) {
		err := SetSidebarVisible(true)
		require.NoError(t, err)

		assert.True(t, GetSidebarVisible())
	})

	t.Run("set sidebar visible to false", func(t *testing.T) {
		err := SetSidebarVisible(false)
		require.NoError(t, err)

		assert.False(t, GetSidebarVisible())
	})

	t.Run("persist sidebar visible setting", func(t *testing.T) {
		err := SetSidebarVisible(true)
		require.NoError(t, err)

		instance = nil
		instanceOnce = newOnce()

		err = Init()
		require.NoError(t, err)

		assert.True(t, GetSidebarVisible(), "SidebarVisible should persist after reload")
	})
}

func TestConfig_ShowFooterHints(t *testing.T) {
	tempDir := t.TempDir()
	testenv.SetTestHome(t, tempDir)

	instance = nil
	instanceOnce = newOnce()

	err := Init()
	require.NoError(t, err)

	t.Run("default show footer hints is false", func(t *testing.T) {
		cfg := Get()
		assert.NotNil(t, cfg)
		assert.False(t, cfg.ShowFooterHints, "ShowFooterHints should default to false")
		assert.False(t, GetShowFooterHints(), "GetShowFooterHints should return false by default")
	})

	t.Run("set show footer hints to true", func(t *testing.T) {
		err := SetShowFooterHints(true)
		require.NoError(t, err)

		assert.True(t, GetShowFooterHints())
	})

	t.Run("set show footer hints to false", func(t *testing.T) {
		err := SetShowFooterHints(false)
		require.NoError(t, err)

		assert.False(t, GetShowFooterHints())
	})

	t.Run("persist show footer hints setting", func(t *testing.T) {
		err := SetShowFooterHints(true)
		require.NoError(t, err)

		instance = nil
		instanceOnce = newOnce()

		err = Init()
		require.NoError(t, err)

		assert.True(t, GetShowFooterHints(), "ShowFooterHints should persist after reload")
	})
}

func TestConfig_LinuxGraphicsMode(t *testing.T) {
	tempDir := t.TempDir()
	testenv.SetTestHome(t, tempDir)

	instance = nil
	instanceOnce = newOnce()

	err := Init()
	require.NoError(t, err)

	t.Run("default mode is auto", func(t *testing.T) {
		assert.Equal(t, LinuxGraphicsModeAuto, GetLinuxGraphicsMode())
	})

	t.Run("persists valid mode", func(t *testing.T) {
		err := SetPreferencesOverrides(PreferencesOverrides{
			Graphics: PreferencesGraphicsOverrides{
				LinuxMode: LinuxGraphicsModeCompat,
			},
		})
		require.NoError(t, err)
		assert.Equal(t, LinuxGraphicsModeCompat, GetLinuxGraphicsMode())
	})

	t.Run("invalid mode falls back to auto", func(t *testing.T) {
		err := SetPreferencesOverrides(PreferencesOverrides{
			Graphics: PreferencesGraphicsOverrides{
				LinuxMode: "broken-mode",
			},
		})
		require.NoError(t, err)
		assert.Equal(t, LinuxGraphicsModeAuto, GetLinuxGraphicsMode())
	})
}

func TestConfig_PreferencesBounds(t *testing.T) {
	testenv.SetTestHome(t, t.TempDir())

	instance = nil
	instanceOnce = newOnce()
	require.NoError(t, Init())

	cases := []struct {
		debounce, wantDebounce, panes, wantPanes int
	}{
		{debounce: 50, wantDebounce: 0, panes: 1, wantPanes: 0},
		{debounce: 40000, wantDebounce: 0, panes: 9, wantPanes: 0},
		{debounce: 500, wantDebounce: 500, panes: 4, wantPanes: 4},
	}
	for _, tc := range cases {
		require.NoError(t, SetPreferencesOverrides(PreferencesOverrides{
			Timeouts: PreferencesTimeoutsOverrides{AutoSaveDebounceMs: tc.debounce},
			Layout:   PreferencesLayoutOverrides{MaxPanes: tc.panes},
		}))
		got := GetPreferencesOverrides()
		assert.Equal(t, tc.wantDebounce, got.Timeouts.AutoSaveDebounceMs, "auto_save_debounce_ms %d", tc.debounce)
		assert.Equal(t, tc.wantPanes, got.Layout.MaxPanes, "max_panes %d", tc.panes)
	}
}

func TestConfig_SaveIsAtomic(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs POSIX directory permissions enforced for a non-root user")
	}
	testenv.SetTestHome(t, t.TempDir())

	instance = nil
	instanceOnce = newOnce()
	require.NoError(t, Init())
	require.NoError(t, SetSidebarVisible(false))

	configPath, err := getConfigPath()
	require.NoError(t, err)
	configDir := filepath.Dir(configPath)
	require.NoError(t, os.Chmod(configDir, 0500))
	t.Cleanup(func() { _ = os.Chmod(configDir, 0755) })

	assert.Error(t, SetSidebarVisible(true))

	var onDisk Config
	_, err = toml.DecodeFile(configPath, &onDisk)
	require.NoError(t, err)
	assert.False(t, onDisk.SidebarVisible)

	leftovers, err := filepath.Glob(filepath.Join(configDir, ".config-*.toml"))
	require.NoError(t, err)
	assert.Empty(t, leftovers)
}

func TestConfig_MalformedTOMLFailsInit(t *testing.T) {
	testenv.SetTestHome(t, t.TempDir())

	instance = nil
	instanceOnce = newOnce()
	require.NoError(t, Init())
	require.NoError(t, SetSidebarVisible(false))

	configPath, err := getConfigPath()
	require.NoError(t, err)
	malformed := []byte(`log_level = "in`)
	require.NoError(t, os.WriteFile(configPath, malformed, 0644))

	ResetForTesting()
	assert.ErrorContains(t, Init(), "failed to decode config")

	onDisk, err := os.ReadFile(configPath)
	require.NoError(t, err)
	assert.Equal(t, malformed, onDisk)
}

func newOnce() sync.Once {
	return sync.Once{}
}

func TestConfig_FeatureFlags(t *testing.T) {
	tempDir := t.TempDir()
	testenv.SetTestHome(t, tempDir)

	instance = nil
	instanceOnce = newOnce()

	err := Init()
	require.NoError(t, err)

	t.Run("defaults to false", func(t *testing.T) {
		flags := GetFeatureFlags()
		assert.False(t, flags.TooltipHints)
		assert.False(t, flags.AppMonitor)
		assert.False(t, flags.CommandLine)
		assert.False(t, flags.Plugins)
	})

	t.Run("reads values from config struct", func(t *testing.T) {
		mu.Lock()
		if instance == nil {
			instance = &Config{}
		}
		instance.FeatureFlags = FeatureFlags{
			TooltipHints: true,
			AppMonitor:   true,
			CommandLine:  true,
			Plugins:      true,
		}
		mu.Unlock()

		flags := GetFeatureFlags()
		assert.True(t, flags.TooltipHints)
		assert.True(t, flags.AppMonitor)
		assert.True(t, flags.CommandLine)
		assert.True(t, flags.Plugins)
	})

	t.Run("env overrides config values", func(t *testing.T) {
		mu.Lock()
		if instance == nil {
			instance = &Config{}
		}
		instance.FeatureFlags = FeatureFlags{
			TooltipHints: false,
			AppMonitor:   false,
			CommandLine:  false,
			Plugins:      false,
		}
		mu.Unlock()

		t.Setenv("YANTA_ENABLE_TOOLTIP_HINTS", "true")
		t.Setenv("YANTA_ENABLE_APP_MONITOR", "1")
		t.Setenv("YANTA_ENABLE_COMMAND_LINE", "true")
		t.Setenv("YANTA_ENABLE_PLUGINS", "true")

		flags := GetFeatureFlags()
		assert.True(t, flags.TooltipHints)
		assert.True(t, flags.AppMonitor)
		assert.True(t, flags.CommandLine)
		assert.True(t, flags.Plugins)
	})

	t.Run("explicit false env disables flag", func(t *testing.T) {
		mu.Lock()
		if instance == nil {
			instance = &Config{}
		}
		instance.FeatureFlags = FeatureFlags{
			TooltipHints: true,
			AppMonitor:   true,
			CommandLine:  true,
			Plugins:      true,
		}
		mu.Unlock()

		t.Setenv("YANTA_ENABLE_TOOLTIP_HINTS", "false")
		t.Setenv("YANTA_ENABLE_APP_MONITOR", "0")
		t.Setenv("YANTA_ENABLE_COMMAND_LINE", "off")
		t.Setenv("YANTA_ENABLE_PLUGINS", "off")

		flags := GetFeatureFlags()
		assert.False(t, flags.TooltipHints)
		assert.False(t, flags.AppMonitor)
		assert.False(t, flags.CommandLine)
		assert.False(t, flags.Plugins)
	})
}

func TestConfig_KeepInBackgroundOnEveryPlatform(t *testing.T) {
	testenv.SetTestHome(t, t.TempDir())
	instance = nil
	instanceOnce = newOnce()
	require.NoError(t, Init())

	require.NoError(t, SetKeepInBackground(true))
	require.NoError(t, SetStartHidden(true))
	assert.True(t, GetKeepInBackground())
	assert.True(t, GetStartHidden())
}
