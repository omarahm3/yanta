// Package logger provides structured logging configuration and utilities.
package logger

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/sirupsen/logrus"

	"yanta/internal/config"
	"yanta/internal/paths"
)

// isTestBinary reports whether the current process is a `go test` run.
// Used so test runs don't append errors to the user's real yanta.log.
func isTestBinary() bool {
	if flag.Lookup("test.v") != nil {
		return true
	}
	exe := strings.ToLower(filepath.Base(os.Args[0]))
	return strings.HasSuffix(exe, ".test") || strings.HasSuffix(exe, ".test.exe")
}

var (
	Log     *logrus.Logger
	logFile *os.File
	mu      sync.Mutex
)

type Config struct {
	Level   string
	LogFile string
	LogDir  string
	MaxSize int64
}

func DefaultConfig() *Config {
	return &Config{
		Level:   "info",
		LogFile: "yanta.log",
		LogDir:  paths.GetLogsPath(),
		MaxSize: 10 * 1024 * 1024,
	}
}

func Init(config *Config) error {
	mu.Lock()
	defer mu.Unlock()

	if logFile != nil {
		logFile.Close()
		logFile = nil
	}

	if config == nil {
		config = DefaultConfig()
	}

	// Under `go test`, never write to the user's real yanta.log. Tests can
	// still opt in to a file target by passing YANTA_LOG_DIR explicitly.
	if isTestBinary() && os.Getenv("YANTA_LOG_DIR") == "" && os.Getenv("YANTA_LOG_FILE") == "" {
		config.LogFile = ""
	}

	Log = logrus.New()

	level, err := logrus.ParseLevel(config.Level)
	if err != nil {
		level = logrus.InfoLevel
	}
	Log.SetLevel(level)

	Log.SetFormatter(&logrus.TextFormatter{
		FullTimestamp:   true,
		TimestampFormat: "2006-01-02 15:04:05",
		ForceColors:     false,
		CallerPrettyfier: func(f *runtime.Frame) (string, string) {
			filename := filepath.Base(f.File)
			return "", fmt.Sprintf("%s:%d %s()", filename, f.Line, f.Function)
		},
	})
	Log.SetReportCaller(false)

	var writers []io.Writer

	if config.LogFile != "" {
		if err := os.MkdirAll(config.LogDir, 0o700); err != nil {
			writeEmergencyLog(config.LogDir, fmt.Sprintf("Failed to create log directory: %v", err))
			return fmt.Errorf("creating log directory %s: %w", config.LogDir, err)
		}

		logFilePath := filepath.Join(config.LogDir, config.LogFile)
		// ponytail: rotates only at startup; size-based in-process rotation (lumberjack) if single sessions outgrow MaxSize
		if info, err := os.Stat(logFilePath); err == nil && config.MaxSize > 0 && info.Size() >= config.MaxSize {
			if err := os.Rename(logFilePath, logFilePath+".1"); err != nil {
				return fmt.Errorf("rotating log file: %w", err)
			}
		}

		file, err := os.OpenFile(logFilePath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
		if err != nil {
			writeEmergencyLog(
				config.LogDir,
				fmt.Sprintf("Failed to open log file %s: %v", logFilePath, err),
			)
			return fmt.Errorf("opening log file %s: %w", logFilePath, err)
		}
		if err := file.Chmod(0o600); err != nil {
			file.Close()
			return fmt.Errorf("chmod log file: %w", err)
		}

		logFile = file // Store globally for cleanup
		writers = append(writers, logFile)
	}

	if isTestBinary() {
		// In tests, keep logrus functional but silent by default so noisy
		// expected-error log lines don't spam `go test` output or the user's
		// real yanta.log. Tests that want visibility can set YANTA_LOG_DIR.
		if len(writers) == 0 {
			writers = append(writers, io.Discard)
		}
	} else {
		writers = append(writers, os.Stdout)
	}

	Log.SetOutput(io.MultiWriter(writers...))
	Log.WithFields(logrus.Fields{
		"level":   config.Level,
		"logFile": config.LogFile,
		"logDir":  config.LogDir,
	}).Info("Logger initialized")

	return nil
}

func Close() error {
	mu.Lock()
	defer mu.Unlock()

	if logFile != nil {
		err := logFile.Close()
		logFile = nil
		if err != nil {
			return fmt.Errorf("closing log file: %w", err)
		}
	}

	if Log != nil {
		Log.SetOutput(os.Stdout)
	}

	return nil
}

func writeEmergencyLog(logDir, message string) {
	emergencyPath := filepath.Join(logDir, "emergency.log")
	f, err := os.OpenFile(emergencyPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "[%s] %s\n", filepath.Base(os.Args[0]), message)
}

func InitFromEnv() error {
	cfg := DefaultConfig()
	cfg.Level = config.GetLogLevel()

	if logFile := os.Getenv("YANTA_LOG_FILE"); logFile != "" {
		cfg.LogFile = logFile
	}

	if logDir := os.Getenv("YANTA_LOG_DIR"); logDir != "" {
		cfg.LogDir = logDir
	}

	return Init(cfg)
}

func GetLogger() *logrus.Logger {
	if Log == nil {
		_ = Init(DefaultConfig())
	}
	return Log
}

func Debug(args ...any) {
	GetLogger().Debug(args...)
}

func Debugf(format string, args ...any) {
	GetLogger().Debugf(format, args...)
}

func Info(args ...any) {
	GetLogger().Info(args...)
}

func Infof(format string, args ...any) {
	GetLogger().Infof(format, args...)
}

func Warn(args ...any) {
	GetLogger().Warn(args...)
}

func Warnf(format string, args ...any) {
	GetLogger().Warnf(format, args...)
}

func Error(args ...any) {
	GetLogger().Error(args...)
}

func Errorf(format string, args ...any) {
	GetLogger().Errorf(format, args...)
}

func Fatal(args ...any) {
	GetLogger().Fatal(args...)
}

func Fatalf(format string, args ...any) {
	GetLogger().Fatalf(format, args...)
}

func Panic(args ...any) {
	GetLogger().Panic(args...)
}

func Panicf(format string, args ...any) {
	GetLogger().Panicf(format, args...)
}

func WithField(key string, value any) *logrus.Entry {
	return GetLogger().WithField(key, value)
}

func WithFields(fields logrus.Fields) *logrus.Entry {
	return GetLogger().WithFields(fields)
}

func WithError(err error) *logrus.Entry {
	return GetLogger().WithError(err)
}
