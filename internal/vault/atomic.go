package vault

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"time"
)

const (
	winErrorAccessDenied     = syscall.Errno(5)
	winErrorSharingViolation = syscall.Errno(32)
	renameRetries            = 5
)

// WriteFileAtomic writes data to a random temp file next to path, fsyncs it and
// renames it over path. The rename replaces a symlink at path rather than
// writing through it, and a crash never leaves a truncated target. The temp name
// ends in .tmp so the document scan skips it and the sync .gitignore covers it.
func WriteFileAtomic(path string, data []byte, perm os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*.tmp")
	if err != nil {
		return fmt.Errorf("creating temp file: %w", err)
	}
	tmpPath := tmp.Name()
	defer func() { _ = os.Remove(tmpPath) }()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("writing temp file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("syncing temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("closing temp file: %w", err)
	}
	if err := os.Chmod(tmpPath, perm); err != nil {
		return fmt.Errorf("chmod temp file: %w", err)
	}
	if err := renameReplacing(tmpPath, path); err != nil {
		return fmt.Errorf("renaming temp file into place: %w", err)
	}
	return nil
}

// renameReplacing retries on Windows, where replacing a file that any reader
// holds open fails because Go opens files without FILE_SHARE_DELETE.
// ponytail: fixed backoff, ~300ms worst case; switch to a longer budget if
// Defender/indexer holds outlast it in practice.
func renameReplacing(src, dst string) error {
	for attempt := 0; ; attempt++ {
		err := os.Rename(src, dst)
		if err == nil || runtime.GOOS != "windows" || attempt == renameRetries ||
			!(errors.Is(err, winErrorAccessDenied) || errors.Is(err, winErrorSharingViolation)) {
			return err
		}
		time.Sleep(time.Duration(attempt+1) * 20 * time.Millisecond)
	}
}
