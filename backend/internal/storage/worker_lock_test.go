package storage

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
)

func TestWorkerLockRejectsSecondAndReleasesAfterClose(t *testing.T) {
	path := filepath.Join(t.TempDir(), "worker.db")
	first, err := AcquireWorker(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	if other, err := AcquireWorker(t.Context(), path); err == nil {
		other.Close()
		t.Fatal("second worker acquired lock")
	} else if !strings.Contains(err.Error(), "уже запущен") {
		t.Fatal(err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	next, err := AcquireWorker(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	if err := next.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestWorkerLockRemainsHeldForProcessContext(t *testing.T) {
	path := filepath.Join(t.TempDir(), "worker.db")
	ctx, cancel := context.WithCancel(t.Context())
	lock, err := AcquireWorker(ctx, path)
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	cancel()
	if err := lock.Close(); err != nil {
		t.Fatal(err)
	}
	next, err := AcquireWorker(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	if err := next.Close(); err != nil {
		t.Fatal(err)
	}
}
