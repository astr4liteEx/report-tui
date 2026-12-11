package lockfile

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestWithSerialisesWriters(t *testing.T) {
	path := filepath.Join(t.TempDir(), "write.lock")
	started := make(chan struct{})
	release := make(chan struct{})
	first := make(chan struct{})
	go func() {
		_ = With(path, func() error {
			close(started)
			<-release
			return nil
		})
		close(first)
	}()
	<-started
	second := make(chan struct{})
	go func() {
		_ = With(path, func() error {
			close(second)
			return nil
		})
	}()
	select {
	case <-second:
		t.Fatal("the second writer did not wait for the lock")
	case <-time.After(50 * time.Millisecond):
	}
	close(release)
	select {
	case <-first:
	case <-time.After(2 * time.Second):
		t.Fatal("the first writer did not finish")
	}
	select {
	case <-second:
	case <-time.After(2 * time.Second):
		t.Fatal("the second writer did not continue")
	}
	if fi, err := os.Stat(path); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("lock file = %v, %v", fi, err)
	}
}
