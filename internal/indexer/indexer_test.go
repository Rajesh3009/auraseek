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

func TestDeleteByDomain(t *testing.T) {
	tempDir := t.TempDir()
	indexPath := filepath.Join(tempDir, "test_purge_index")

	idx, err := Open(indexPath)
	if err != nil {
		t.Fatalf("failed to open indexer: %v", err)
	}
	defer idx.Close()

	ctx := context.Background()

	// Index 2 pages from spam.com, 1 page from good.com
	_ = idx.IndexPage(IndexedPage{
		URL:       "https://spam.com/1",
		Title:     "Spam 1",
		Domain:    "spam.com",
		Body:      "Buy cheap stuff now",
		CrawledAt: time.Now(),
	})
	_ = idx.IndexPage(IndexedPage{
		URL:       "https://sub.spam.com/2",
		Title:     "Spam 2",
		Domain:    "sub.spam.com",
		Body:      "More spam",
		CrawledAt: time.Now(),
	})
	_ = idx.IndexPage(IndexedPage{
		URL:       "https://good.com/1",
		Title:     "Good Page",
		Domain:    "good.com",
		Body:      "Quality content",
		CrawledAt: time.Now(),
	})

	totalBefore, _ := idx.TotalPages(ctx)
	if totalBefore != 3 {
		t.Fatalf("expected 3 total pages before purge, got %d", totalBefore)
	}

	// Purge spam.com (should delete spam.com and sub.spam.com)
	deleted, err := idx.DeleteByDomain(ctx, "spam.com")
	if err != nil {
		t.Fatalf("DeleteByDomain failed: %v", err)
	}
	if deleted != 2 {
		t.Fatalf("expected 2 deleted docs, got %d", deleted)
	}

	totalAfter, _ := idx.TotalPages(ctx)
	if totalAfter != 1 {
		t.Fatalf("expected 1 total page remaining, got %d", totalAfter)
	}
}

func TestCamelCaseAndIdentifierSearch(t *testing.T) {
	idx, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("open indexer: %v", err)
	}
	defer idx.Close()

	ctx := context.Background()

	if err := idx.IndexPage(IndexedPage{
		URL:    "https://example.com/1",
		Title:  "Test Search Guide",
		Domain: "example.com",
		Body:   "Learn how Test Search works.",
	}); err != nil {
		t.Fatalf("index page 1: %v", err)
	}

	if err := idx.IndexPage(IndexedPage{
		URL:    "https://example.com/2",
		Title:  "HTTPServer_v2Config",
		Domain: "example.com",
		Body:   "Configure HTTPServer_v2Config in production.",
	}); err != nil {
		t.Fatalf("index page 2: %v", err)
	}

	if err := idx.IndexImage(IndexedImage{
		ImageURL:  "https://example.com/img.png",
		PageURL:   "https://example.com/1",
		PageTitle: "Test Search Guide",
		Alt:       "Test Search Diagram",
		Domain:    "example.com",
	}); err != nil {
		t.Fatalf("index image: %v", err)
	}

	// Searching "TestSearch" should match "Test Search Guide"
	res, err := idx.Search(ctx, "TestSearch", 1, 10)
	if err != nil {
		t.Fatalf("search TestSearch: %v", err)
	}
	if res.Total == 0 {
		t.Fatalf("expected hits for 'TestSearch', got 0")
	}

	// Searching "HTTP Server" should match "HTTPServer_v2Config"
	res2, err := idx.Search(ctx, "HTTP Server", 1, 10)
	if err != nil {
		t.Fatalf("search HTTP Server: %v", err)
	}
	if res2.Total == 0 {
		t.Fatalf("expected hits for 'HTTP Server', got 0")
	}

	// Image search "TestSearch" should match "Test Search Diagram"
	imgRes, err := idx.SearchImages(ctx, "TestSearch", 1, 10)
	if err != nil {
		t.Fatalf("image search TestSearch: %v", err)
	}
	if imgRes.Total == 0 {
		t.Fatalf("expected image hits for 'TestSearch', got 0")
	}
}
