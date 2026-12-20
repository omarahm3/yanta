// Package config handles application configuration loading and management.
package config

import (
	"bytes"
	"flag"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"

	"github.com/BurntSushi/toml"
	"github.com/sirupsen/logrus"
)

type GitSyncConfig struct {
	Enabled        bool   `toml:"enabled"`
	AutoCommit     bool   `toml:"auto_commit"`
	AutoPush       bool   `toml:"auto_push"`
	CommitInterval int    `toml:"commit_interval"` // minutes between auto-commits, 0 = manual only
	Branch         string `toml:"branch"`          // branch to sync, empty = use current branch
}

type BackupConfig struct {
	Enabled    bool `toml:"enabled"`
	MaxBackups int  `toml:"max_backups"` // number of backups to retain, 0 = unlimited
}

type HotkeyConfig struct {
	QuickCaptureEnabled   bool     `toml:"quick_capture_enabled"`
	QuickCaptureModifiers []string `toml:"quick_capture_modifiers"` // e.g., ["Ctrl", "Shift"]
	QuickCaptureKey       string   `toml:"quick_capture_key"`       // e.g., "n"
}

type WindowGeometry struct {
	X         int  `toml:"x"`
	Y         int  `toml:"y"`
	Width     int  `toml:"width"`
	Height    int  `toml:"height"`
	Maximised bool `toml:"maximised"`
}

// FeatureFlags defines launch-time feature gates loaded from config.toml [feature_flags].
// Environment variables can override each flag at runtime.
type FeatureFlags struct {
	TooltipHints bool `toml:"tooltip_hints"`
	AppMonitor   bool `toml:"app_monitor"`
	CommandLine  bool `toml:"command_line"`
	Plugins      bool `toml:"plugins"`
}

// PreferencesTimeoutsOverrides holds user-configurable timeout/debounce overrides.
// Stored in config.toml under [preferences.timeouts]. Only non-zero values are applied.
type PreferencesTimeoutsOverrides struct {
	AutoSaveDebounceMs        int `toml:"auto_save_debounce_ms"`
	TooltipHoverDelay         int `toml:"tooltip_hover_delay"`
	TooltipFocusDelay         int `toml:"tooltip_focus_delay"`
	ScrollDebounceMs          int `toml:"scroll_debounce_ms"`
	SearchDebounceMs          int `toml:"search_debounce_ms"`
	SavePersistenceDebounceMs int `toml:"save_persistence_debounce_ms"`
}

type PreferencesShortcutsOverrides struct {
	Global       map[string]string `toml:"global"`
	Sidebar      map[string]string `toml:"sidebar"`
	Document     map[string]string `toml:"document"`
	Dashboard    map[string]string `toml:"dashboard"`
	Journal      map[string]string `toml:"journal"`
	Projects     map[string]string `toml:"projects"`
	QuickCapture map[string]string `toml:"quick_capture"`
	Settings     map[string]string `toml:"settings"`
	CommandLine  map[string]string `toml:"command_line"`
	Search       map[string]string `toml:"search"`
	Pane         map[string]string `toml:"pane"`
}

type PreferencesLayoutOverrides struct {
	MaxPanes int `toml:"max_panes"`
}

type PreferencesGraphicsOverrides struct {
	LinuxMode string `toml:"linux_mode"`
}

type PreferencesAppearanceOverrides struct {
	Theme string `toml:"theme"` // "dark", "light", "system" (empty = default)
}

// PreferencesPluginConfig holds key-value overrides for a single plugin.
// Schema validation is done on the frontend; backend stores and passes through.
type PreferencesPluginConfig map[string]any

// PreferencesOverrides holds user-configurable overrides for shortcuts, timeouts, layout, and plugins.
// Stored in config.toml under [preferences]. Plugin config under [preferences.plugins.<plugin-id>].
type PreferencesOverrides struct {
	Timeouts   PreferencesTimeoutsOverrides       `toml:"timeouts"`
	Shortcuts  PreferencesShortcutsOverrides      `toml:"shortcuts"`
	Layout     PreferencesLayoutOverrides         `toml:"layout"`
	Graphics   PreferencesGraphicsOverrides       `toml:"graphics"`
	Appearance PreferencesAppearanceOverrides     `toml:"appearance"`
	Plugins    map[string]PreferencesPluginConfig `toml:"plugins"`
}

type Config struct {
	LogLevel             string               `toml:"log_level"`
	KeepInBackground     bool                 `toml:"keep_in_background"`
	StartHidden          bool                 `toml:"start_hidden"`
	DataDirectory        string               `toml:"data_directory"`
	GitSync              GitSyncConfig        `toml:"git_sync"`
	Backup               BackupConfig         `toml:"backup"`
	LinuxWindowMode      string               `toml:"linux_window_mode"`
	AppScale             float64              `toml:"app_scale"`
	Hotkey               HotkeyConfig         `toml:"hotkey"`
	WindowGeometry       WindowGeometry       `toml:"window_geometry"`
	SidebarVisible       bool                 `toml:"sidebar_visible"`
	ShowFooterHints      bool                 `toml:"show_footer_hints"`
	ShowShortcutTooltips bool                 `toml:"show_shortcut_tooltips"`
	FeatureFlags         FeatureFlags         `toml:"feature_flags"`
	Preferences          PreferencesOverrides `toml:"preferences"`
	MCP                  MCPConfig            `toml:"mcp"`
}

// MCPConfig configures the Model Context Protocol server that exposes the vault
// to external agents (Claude Code, Codex, opencode, ...). Disabled by default.
type MCPConfig struct {
	Enabled         bool `toml:"enabled"`
	Port            int  `toml:"port"`
	AllowHardDelete bool `toml:"allow_hard_delete"`
}

const (
	WindowModeNormal    = "normal"
	WindowModeFrameless = "frameless"

	LinuxGraphicsModeAuto     = "auto"
	LinuxGraphicsModeNative   = "native"
	LinuxGraphicsModeCompat   = "compat"
	LinuxGraphicsModeSoftware = "software"

	ThemeDark   = "dark"
	ThemeLight  = "light"
	ThemeSystem = "system"
)

var (
	instance     *Config
	instanceOnce sync.Once
	mu           sync.RWMutex
)

func Init() error {
	var initErr error
	instanceOnce.Do(func() {
		cfg := &Config{
			LogLevel:         "info",
			KeepInBackground: false,
			StartHidden:      false,
			AppScale:         1.0,
			SidebarVisible:   true,
			Backup: BackupConfig{
				Enabled:    true,
				MaxBackups: 10,
			},
		}

		configPath, err := getConfigPath()
		if err != nil {
			instance = cfg
			return
		}

		if _, err := os.Stat(configPath); !os.IsNotExist(err) {
			if _, err := toml.DecodeFile(configPath, cfg); err != nil {
				initErr = fmt.Errorf("failed to decode config: %w", err)
				instance = &Config{
					LogLevel:         "info",
					KeepInBackground: false,
					StartHidden:      false,
				}
				return
			}
		}

		if cfg.LogLevel == "" {
			cfg.LogLevel = "info"
		}

		if _, err := logrus.ParseLevel(cfg.LogLevel); err != nil {
			initErr = fmt.Errorf("invalid log_level in config: %w", err)
			instance = cfg
			return
		}

		if level := os.Getenv("YANTA_LOG_LEVEL"); level != "" {
			if _, err := logrus.ParseLevel(strings.ToLower(level)); err != nil {
				initErr = fmt.Errorf("invalid YANTA_LOG_LEVEL: %w", err)
				instance = cfg
				return
			}
		}

		if cfg.AppScale < 0.75 || cfg.AppScale > 2.0 {
			cfg.AppScale = 1.0
		}

		logrus.WithFields(logrus.Fields{
			"tooltip_hints": resolveFeatureFlag(cfg.FeatureFlags.TooltipHints, "YANTA_ENABLE_TOOLTIP_HINTS"),
			"app_monitor":   resolveFeatureFlag(cfg.FeatureFlags.AppMonitor, "YANTA_ENABLE_APP_MONITOR"),
			"command_line":  resolveFeatureFlag(cfg.FeatureFlags.CommandLine, "YANTA_ENABLE_COMMAND_LINE"),
			"plugins":       resolveFeatureFlag(cfg.FeatureFlags.Plugins, "YANTA_ENABLE_PLUGINS"),
		}).Info("feature flags resolved")

		instance = cfg
	})
	return initErr
}

// Get returns a copy of the active config. Callers hold the pointer past the
// read lock while setters mutate the shared instance under the write lock, so
// handing out the instance itself would race.
func Get() *Config {
	mu.RLock()
	defer mu.RUnlock()

	if instance == nil {
		return &Config{LogLevel: "info"}
	}
	cfg := *instance
	cfg.Hotkey.QuickCaptureModifiers = slices.Clone(instance.Hotkey.QuickCaptureModifiers)

	s := &cfg.Preferences.Shortcuts
	s.Global = maps.Clone(s.Global)
	s.Sidebar = maps.Clone(s.Sidebar)
	s.Document = maps.Clone(s.Document)
	s.Dashboard = maps.Clone(s.Dashboard)
	s.Journal = maps.Clone(s.Journal)
	s.Projects = maps.Clone(s.Projects)
	s.QuickCapture = maps.Clone(s.QuickCapture)
	s.Settings = maps.Clone(s.Settings)
	s.CommandLine = maps.Clone(s.CommandLine)
	s.Search = maps.Clone(s.Search)
	s.Pane = maps.Clone(s.Pane)

	if instance.Preferences.Plugins != nil {
		// ponytail: nested values inside a plugin config are still shared; switch
		// to a recursive copy if a caller ever mutates them in place.
		cfg.Preferences.Plugins = make(map[string]PreferencesPluginConfig, len(instance.Preferences.Plugins))
		for id, pc := range instance.Preferences.Plugins {
			cfg.Preferences.Plugins[id] = maps.Clone(pc)
		}
	}
	return &cfg
}

func GetLogLevel() string {
	if level := os.Getenv("YANTA_LOG_LEVEL"); level != "" {
		return strings.ToLower(level)
	}
	return Get().LogLevel
}

func SetLogLevel(level string) error {
	if _, err := logrus.ParseLevel(level); err != nil {
		return fmt.Errorf("invalid log level: %w", err)
	}

	mu.Lock()
	defer mu.Unlock()

	if instance == nil {
		instance = &Config{}
	}

	instance.LogLevel = level
	return save(instance)
}

func GetKeepInBackground() bool {
	if runtime.GOOS == "linux" {
		return false
	}
	return Get().KeepInBackground
}

func SetKeepInBackground(keep bool) error {
	if runtime.GOOS == "linux" {
		return fmt.Errorf("keep_in_background is not supported on Linux")
	}

	mu.Lock()
	defer mu.Unlock()

	if instance == nil {
		instance = &Config{}
	}

	instance.KeepInBackground = keep

	if !keep {
		instance.StartHidden = false
	}

	return save(instance)
}

func GetStartHidden() bool {
	if runtime.GOOS == "linux" {
		return false
	}
	cfg := Get()
	return cfg.KeepInBackground && cfg.StartHidden
}

func SetStartHidden(hidden bool) error {
	if runtime.GOOS == "linux" {
		return fmt.Errorf("start_hidden is not supported on Linux")
	}

	mu.Lock()
	defer mu.Unlock()

	if instance == nil {
		instance = &Config{}
	}

	if hidden && !instance.KeepInBackground {
		return fmt.Errorf("cannot enable start_hidden when keep_in_background is disabled")
	}

	instance.StartHidden = hidden
	return save(instance)
}

func getConfigPath() (string, error) {
	root, err := getAppRootDirectory()
	if err != nil {
		return "", fmt.Errorf("failed to get app root directory: %w", err)
	}
	return filepath.Join(root, "config.toml"), nil
}

func save(cfg *Config) error {
	configPath, err := getConfigPath()
	if err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(configPath), 0755); err != nil {
		return fmt.Errorf("failed to create config directory: %w", err)
	}

	var buf bytes.Buffer
	if err := toml.NewEncoder(&buf).Encode(cfg); err != nil {
		return fmt.Errorf("failed to encode config: %w", err)
	}

	// ponytail: copy of vault.WriteFileAtomic, which config cannot import
	// (vault -> paths -> config); move it to a leaf package to share it.
	tmp, err := os.CreateTemp(filepath.Dir(configPath), ".config-*.toml")
	if err != nil {
		return fmt.Errorf("failed to create temp config file: %w", err)
	}
	tmpPath := tmp.Name()
	defer func() { _ = os.Remove(tmpPath) }()

	if _, err := tmp.Write(buf.Bytes()); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("failed to write temp config file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("failed to sync temp config file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("failed to close temp config file: %w", err)
	}
	if err := os.Rename(tmpPath, configPath); err != nil {
		return fmt.Errorf("failed to replace config file: %w", err)
	}
	return nil
}

func GetDataDirectory() string {
	if envDir := os.Getenv("YANTA_HOME"); envDir != "" {
		return envDir
	}

	cfg := Get()
	if cfg.DataDirectory != "" {
		return cfg.DataDirectory
	}

	root, err := getAppRootDirectory()
	if err != nil {
		home, _ := os.UserHomeDir()
		return filepath.Join(home, ".yanta")
	}
	return root
}

// IsDataDirectoryOverridden returns true if YANTA_HOME is set, which takes
// precedence over config file settings. This is useful for warning users that
// changing the data directory via the UI won't take effect.
func IsDataDirectoryOverridden() bool {
	return os.Getenv("YANTA_HOME") != ""
}

// GetAppHomeEnvVar returns the value of YANTA_HOME if set, empty string otherwise.
func GetAppHomeEnvVar() string {
	return os.Getenv("YANTA_HOME")
}

// GetAppRootDirectory returns the base directory used for app-scoped files
// (config, logs, plugins, crashes). Precedence:
// 1. YANTA_HOME
// 2. ~/.yanta
func GetAppRootDirectory() string {
	root, err := getAppRootDirectory()
	if err != nil {
		home, _ := os.UserHomeDir()
		return filepath.Join(home, ".yanta")
	}
	return root
}

// MCPDiscoveryPath returns the path to the MCP discovery file (mcp.json). The
// running app writes it (internal/mcpctl) and the `yanta mcp` bridge reads it
// (internal/mcpbridge); centralizing the path here keeps writer and reader from
// ever drifting apart.
func MCPDiscoveryPath() string {
	return filepath.Join(GetAppRootDirectory(), "mcp.json")
}

// testIsolatedEnvVar mirrors testenv.IsolatedEnvVar; config cannot import testenv.
const testIsolatedEnvVar = "YANTA_TEST_ISOLATED"

func getAppRootDirectory() (string, error) {
	if envDir := os.Getenv("YANTA_HOME"); envDir != "" {
		return envDir, nil
	}
	if flag.Lookup("test.v") != nil && os.Getenv(testIsolatedEnvVar) == "" {
		return "", fmt.Errorf("refusing to use the real ~/.yanta under go test; call testenv.SetTestHome or testenv.SetTestAppHome first")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("failed to get home directory: %w", err)
	}
	return filepath.Join(home, ".yanta"), nil
}

func SetDataDirectory(dir string) error {
	mu.Lock()
	defer mu.Unlock()

	if instance == nil {
		instance = &Config{}
	}

	instance.DataDirectory = dir
	return save(instance)
}

func GetGitSyncConfig() GitSyncConfig {
	cfg := Get()
	return cfg.GitSync
}

func GetMCPConfig() MCPConfig {
	m := Get().MCP
	// An explicit YANTA_ENABLE_MCP overrides config in both directions (0/false
	// disables even when config enables), matching how other flags resolve.
	if v, ok := parseEnvBool("YANTA_ENABLE_MCP"); ok {
		m.Enabled = v
	}
	return m
}

func SetMCPConfig(mcpCfg MCPConfig) error {
	mu.Lock()
	defer mu.Unlock()

	if instance == nil {
		instance = &Config{}
	}

	instance.MCP = mcpCfg
	return save(instance)
}

func SetGitSyncConfig(gitCfg GitSyncConfig) error {
	if strings.HasPrefix(gitCfg.Branch, "-") {
		return fmt.Errorf("invalid branch %q: must not start with '-'", gitCfg.Branch)
	}

	mu.Lock()
	defer mu.Unlock()

	if instance == nil {
		instance = &Config{}
	}

	instance.GitSync = gitCfg
	return save(instance)
}

func ResetForTesting() {
	mu.Lock()
	defer mu.Unlock()
	instance = nil
	instanceOnce = sync.Once{}
}

func GetLinuxWindowMode() string {
	cfg := Get()
	if cfg.LinuxWindowMode == "" {
		return WindowModeNormal
	}
	return cfg.LinuxWindowMode
}

func SetLinuxWindowMode(mode string) error {
	if mode != WindowModeNormal && mode != WindowModeFrameless {
		return fmt.Errorf("invalid window mode: %s (must be 'normal' or 'frameless')", mode)
	}

	mu.Lock()
	defer mu.Unlock()

	if instance == nil {
		instance = &Config{}
	}

	instance.LinuxWindowMode = mode
	return save(instance)
}

func IsLinuxFrameless() bool {
	return runtime.GOOS == "linux" && GetLinuxWindowMode() == WindowModeFrameless
}

func GetAppScale() float64 {
	cfg := Get()
	if cfg.AppScale < 0.75 || cfg.AppScale > 2.0 {
		return 1.0
	}
	return cfg.AppScale
}

func SetAppScale(scale float64) error {
	if scale < 0.75 || scale > 2.0 {
		return fmt.Errorf("app scale must be between 0.75 and 2.0")
	}

	mu.Lock()
	defer mu.Unlock()

	if instance == nil {
		instance = &Config{}
	}

	instance.AppScale = scale
	return save(instance)
}

func GetBackupConfig() BackupConfig {
	cfg := Get()
	return cfg.Backup
}

func SetBackupConfig(backupCfg BackupConfig) error {
	mu.Lock()
	defer mu.Unlock()

	if instance == nil {
		instance = &Config{}
	}

	instance.Backup = backupCfg
	return save(instance)
}

// GetDefaultHotkeyConfig returns platform-specific default hotkey configuration.
// Windows: Ctrl+Shift+N enabled by default.
// macOS/Linux: disabled (users should configure via system/WM shortcuts).
func GetDefaultHotkeyConfig() HotkeyConfig {
	if runtime.GOOS == "windows" {
		return HotkeyConfig{
			QuickCaptureEnabled:   true,
			QuickCaptureModifiers: []string{"Ctrl", "Shift"},
			QuickCaptureKey:       "N",
		}
	}
	// macOS and Linux: disabled by default
	return HotkeyConfig{
		QuickCaptureEnabled:   false,
		QuickCaptureModifiers: []string{"Ctrl", "Shift"},
		QuickCaptureKey:       "N",
	}
}

func GetHotkeyConfig() HotkeyConfig {
	cfg := Get()
	// If not configured, return platform defaults
	if cfg.Hotkey.QuickCaptureKey == "" {
		return GetDefaultHotkeyConfig()
	}
	return cfg.Hotkey
}

func SetHotkeyConfig(hotkeyCfg HotkeyConfig) error {
	mu.Lock()
	defer mu.Unlock()

	if instance == nil {
		instance = &Config{}
	}

	instance.Hotkey = hotkeyCfg
	return save(instance)
}

func GetWindowGeometry() WindowGeometry {
	return Get().WindowGeometry
}

func SetWindowGeometry(geom WindowGeometry) error {
	mu.Lock()
	defer mu.Unlock()

	if instance == nil {
		instance = &Config{}
	}

	instance.WindowGeometry = geom
	return save(instance)
}

func GetSidebarVisible() bool {
	return Get().SidebarVisible
}

func SetSidebarVisible(visible bool) error {
	mu.Lock()
	defer mu.Unlock()

	if instance == nil {
		instance = &Config{}
	}

	instance.SidebarVisible = visible
	return save(instance)
}

func GetShowFooterHints() bool {
	return Get().ShowFooterHints
}

func SetShowFooterHints(show bool) error {
	mu.Lock()
	defer mu.Unlock()

	if instance == nil {
		instance = &Config{}
	}

	instance.ShowFooterHints = show
	return save(instance)
}

func GetShowShortcutTooltips() bool {
	return Get().ShowShortcutTooltips
}

func SetShowShortcutTooltips(show bool) error {
	mu.Lock()
	defer mu.Unlock()

	if instance == nil {
		instance = &Config{}
	}

	instance.ShowShortcutTooltips = show
	return save(instance)
}

func GetPreferencesOverrides() PreferencesOverrides {
	cfg := Get()
	if cfg == nil {
		return PreferencesOverrides{}
	}
	return cfg.Preferences
}

func SetPreferencesOverrides(overrides PreferencesOverrides) error {
	validated := validatePreferencesOverrides(overrides)
	mu.Lock()
	defer mu.Unlock()

	if instance == nil {
		instance = &Config{}
	}

	instance.Preferences = validated
	return save(instance)
}

func parseEnvBool(name string) (bool, bool) {
	raw, ok := os.LookupEnv(name)
	if !ok {
		return false, false
	}
	value := strings.TrimSpace(strings.ToLower(raw))
	switch value {
	case "1", "true", "yes", "on":
		return true, true
	case "0", "false", "no", "off":
		return false, true
	default:
		return false, false
	}
}

func resolveFeatureFlag(configValue bool, envName string) bool {
	if envValue, ok := parseEnvBool(envName); ok {
		return envValue
	}
	return configValue
}

// GetFeatureFlags returns resolved feature flags with env vars taking precedence over config.
func GetFeatureFlags() FeatureFlags {
	cfg := Get()
	return FeatureFlags{
		TooltipHints: resolveFeatureFlag(cfg.FeatureFlags.TooltipHints, "YANTA_ENABLE_TOOLTIP_HINTS"),
		AppMonitor:   resolveFeatureFlag(cfg.FeatureFlags.AppMonitor, "YANTA_ENABLE_APP_MONITOR"),
		CommandLine:  resolveFeatureFlag(cfg.FeatureFlags.CommandLine, "YANTA_ENABLE_COMMAND_LINE"),
		Plugins:      resolveFeatureFlag(cfg.FeatureFlags.Plugins, "YANTA_ENABLE_PLUGINS"),
	}
}

func GetLinuxGraphicsMode() string {
	mode := GetPreferencesOverrides().Graphics.LinuxMode
	if mode == "" {
		return LinuxGraphicsModeAuto
	}

	switch mode {
	case LinuxGraphicsModeAuto, LinuxGraphicsModeNative, LinuxGraphicsModeCompat, LinuxGraphicsModeSoftware:
		return mode
	default:
		return LinuxGraphicsModeAuto
	}
}

// validatePreferencesOverrides validates and sanitizes overrides.
// Invalid values are reset to zero (meaning "use default"); unknown shortcut keys are ignored.
func validatePreferencesOverrides(overrides PreferencesOverrides) PreferencesOverrides {
	validated := overrides

	// Timeouts: bounds 100-30000 ms for debounce values
	const minMs, maxMs = 100, 30000
	if validated.Timeouts.AutoSaveDebounceMs != 0 {
		if validated.Timeouts.AutoSaveDebounceMs < minMs || validated.Timeouts.AutoSaveDebounceMs > maxMs {
			logrus.Warnf("preferences.timeouts.auto_save_debounce_ms %d out of range [%d,%d], using default",
				validated.Timeouts.AutoSaveDebounceMs, minMs, maxMs)
			validated.Timeouts.AutoSaveDebounceMs = 0
		}
	}
	if validated.Timeouts.TooltipHoverDelay != 0 {
		if validated.Timeouts.TooltipHoverDelay < 0 || validated.Timeouts.TooltipHoverDelay > maxMs {
			logrus.Warnf("preferences.timeouts.tooltip_hover_delay %d out of range [0,%d], using default",
				validated.Timeouts.TooltipHoverDelay, maxMs)
			validated.Timeouts.TooltipHoverDelay = 0
		}
	}
	if validated.Timeouts.TooltipFocusDelay != 0 {
		if validated.Timeouts.TooltipFocusDelay < 0 || validated.Timeouts.TooltipFocusDelay > maxMs {
			validated.Timeouts.TooltipFocusDelay = 0
		}
	}

	// Layout: max_panes 2-8
	if validated.Layout.MaxPanes != 0 {
		if validated.Layout.MaxPanes < 2 || validated.Layout.MaxPanes > 8 {
			logrus.Warnf("preferences.layout.max_panes %d out of range [2,8], using default",
				validated.Layout.MaxPanes)
			validated.Layout.MaxPanes = 0
		}
	}

	// Graphics: linux_mode enum
	if validated.Graphics.LinuxMode != "" {
		switch validated.Graphics.LinuxMode {
		case LinuxGraphicsModeAuto, LinuxGraphicsModeNative, LinuxGraphicsModeCompat, LinuxGraphicsModeSoftware:
			// valid
		default:
			logrus.Warnf("preferences.graphics.linux_mode %q is invalid, using default", validated.Graphics.LinuxMode)
			validated.Graphics.LinuxMode = ""
		}
	}

	// Appearance: theme enum
	if validated.Appearance.Theme != "" {
		switch validated.Appearance.Theme {
		case ThemeDark, ThemeLight, ThemeSystem:
			// valid
		default:
			logrus.Warnf("preferences.appearance.theme %q is invalid, using default", validated.Appearance.Theme)
			validated.Appearance.Theme = ""
		}
	}

	return validated
}

// GetTheme returns the configured theme, falling back to "system" if unset or invalid.
func GetTheme() string {
	theme := GetPreferencesOverrides().Appearance.Theme
	switch theme {
	case ThemeDark, ThemeLight, ThemeSystem:
		return theme
	default:
		return ThemeSystem
	}
}
