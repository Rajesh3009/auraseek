package indexer

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

func TestIndexerDiskSize(t *testing.T) {
	tempDir := t.TempDir()
	indexPath := filepath.Join(tempDir, "test_index")

	idx, err := Open(indexPath)
	if err != nil {
		t.Fatalf("failed to open indexer: %v", err)
	}
	defer idx.Close()

	// Index a dummy page
	err = idx.IndexPage(IndexedPage{
		URL:         "https://example.com/test",
		Title:       "Test Page",
		Description: "A page for testing disk size calculation",
		Domain:      "example.com",
		Body:        "Hello world this is full text indexing test content.",
		CrawledAt:   time.Now(),
	})
	if err != nil {
		t.Fatalf("IndexPage failed: %v", err)
	}

	total, err := idx.TotalPages(context.Background())
	if err != nil {
		t.Fatalf("TotalPages failed: %v", err)
	}
	if total != 1 {
		t.Fatalf("expected 1 total page, got %d", total)
	}

	diskSize, err := idx.DiskSize()
	if err != nil {
		t.Fatalf("DiskSize failed: %v", err)
	}
	if diskSize <= 0 {
		t.Fatalf("expected positive index disk size, got %d", diskSize)
	}
}
