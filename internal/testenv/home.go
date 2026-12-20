// Package testenv provides test environment setup and utilities.
package testenv

import (
	"runtime"
	"testing"
)

// IsolatedEnvVar marks a test process as pointed away from the real ~/.yanta.
// config.getAppRootDirectory refuses to resolve the real home under go test
// unless it is set.
const IsolatedEnvVar = "YANTA_TEST_ISOLATED"

// SetTestHome points the user home at dir and blanks YANTA_HOME so the app
// root resolves to dir/.yanta. On Windows, os.UserHomeDir() uses USERPROFILE,
// on Unix it uses HOME. Values are restored when the test ends.
//
// Usage:
//
//	func TestMyFunc(t *testing.T) {
//	    testenv.SetTestHome(t, t.TempDir())
//	    // ... test code
//	}
func SetTestHome(t *testing.T, dir string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Setenv("USERPROFILE", dir)
	}
	t.Setenv("HOME", dir)
	t.Setenv("YANTA_HOME", "")
	t.Setenv(IsolatedEnvVar, "1")
}

// SetTestAppHome sets YANTA_HOME for the duration of the test.
func SetTestAppHome(t *testing.T, dir string) {
	t.Helper()
	t.Setenv("YANTA_HOME", dir)
	t.Setenv(IsolatedEnvVar, "1")
}
