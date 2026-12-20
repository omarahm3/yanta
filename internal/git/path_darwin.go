package git

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// A Finder/Dock launch inherits launchd's PATH (/usr/bin:/bin:/usr/sbin:/sbin),
// which resolves only Apple's git shim and hides Homebrew git and its helpers.
func init() {
	dirs := filepath.SplitList(os.Getenv("PATH"))
	var missing []string
	for _, d := range []string{"/opt/homebrew/bin", "/usr/local/bin"} {
		if !slices.Contains(dirs, d) {
			missing = append(missing, d)
		}
	}
	if len(missing) == 0 {
		return
	}
	if err := os.Setenv("PATH", strings.Join(append(missing, dirs...), string(os.PathListSeparator))); err != nil {
		panic("git: prepend Homebrew dirs to PATH: " + err.Error())
	}
}
