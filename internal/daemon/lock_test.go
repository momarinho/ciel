package daemon

import (
	"path/filepath"
	"testing"
)

func TestAcquireUILock(t *testing.T) {
	lockPath := filepath.Join(t.TempDir(), "ciel-ui.lock")

	release1, ok := AcquireUILock(lockPath)
	if !ok || release1 == nil {
		t.Fatalf("expected first UI lock to succeed")
	}

	if release2, ok := AcquireUILock(lockPath); ok || release2 != nil {
		if release2 != nil {
			release2()
		}
		t.Fatalf("expected second UI lock to fail while first is held")
	}

	release1()

	release3, ok := AcquireUILock(lockPath)
	if !ok || release3 == nil {
		t.Fatalf("expected UI lock to succeed after release")
	}
	release3()
}
