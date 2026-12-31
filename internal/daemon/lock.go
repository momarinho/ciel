package daemon

import (
	"os"
	"path/filepath"
	"syscall"

	"github.com/momarinho/ciel/internal/ipc"
)

// DefaultUILockPath returns the lockfile path ensuring at most one interactive
// Ciel TUI window runs at a time (daemon, ctl, and desktop shell clients excluded).
func DefaultUILockPath() string {
	return filepath.Join(filepath.Dir(ipc.DefaultSocketPath()), "ciel-ui.lock")
}

// AcquireUILock acquires a non-blocking exclusive flock on path.
// Returns (release, true) if acquired, or (nil, false) if another UI holds it.
func AcquireUILock(path string) (func(), bool) {
	if path == "" {
		path = DefaultUILockPath()
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return func() {}, true
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return func() {}, true
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		return nil, false
	}
	release := func() {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		_ = f.Close()
	}
	return release, true
}
