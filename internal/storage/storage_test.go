package storage

import (
	"path/filepath"
	"testing"
)

func TestStorageMetricsAndDiskSize(t *testing.T) {
	tempDir := t.TempDir()
	dbPath := filepath.Join(tempDir, "test_crawler.db")

	store, err := Open(dbPath)
	if err != nil {
		t.Fatalf("failed to open storage: %v", err)
	}
	defer store.Close()

	// Initial total data usage should be 0 (no seeded jobs)
	initialUsage, err := store.GetTotalDataUsage()
	if err != nil {
		t.Fatalf("GetTotalDataUsage failed: %v", err)
	}
	if initialUsage != 0 {
		t.Fatalf("expected 0 initial data usage, got %d", initialUsage)
	}

	// Record data usage increments
	newTotal, err := store.RecordDataUsage(1024 * 50) // 50 KB
	if err != nil {
		t.Fatalf("RecordDataUsage failed: %v", err)
	}
	if newTotal != 1024*50 {
		t.Fatalf("expected 51200 bytes, got %d", newTotal)
	}

	newTotal, err = store.RecordDataUsage(1024 * 50)
	if err != nil {
		t.Fatalf("RecordDataUsage failed: %v", err)
	}
	if newTotal != 1024*100 {
		t.Fatalf("expected 102400 bytes, got %d", newTotal)
	}

	// Verify persistence via GetTotalDataUsage
	usage, err := store.GetTotalDataUsage()
	if err != nil {
		t.Fatalf("GetTotalDataUsage failed: %v", err)
	}
	if usage != 1024*100 {
		t.Fatalf("expected 102400 bytes, got %d", usage)
	}

	// Verify DiskSize returns a positive size for the bbolt database file
	diskSize, err := store.DiskSize()
	if err != nil {
		t.Fatalf("DiskSize failed: %v", err)
	}
	if diskSize <= 0 {
		t.Fatalf("expected positive disk size, got %d", diskSize)
	}
}
