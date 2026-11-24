package crawler

import (
	"path/filepath"
	"testing"
	"time"

	"search_engine_go/internal/indexer"
	"search_engine_go/internal/storage"
)

func TestStartJobAutoAddsToAllowlist(t *testing.T) {
	tempDir := t.TempDir()
	dbPath := filepath.Join(tempDir, "crawler_allow_test.db")
	indexPath := filepath.Join(tempDir, "index_allow_test")

	store, err := storage.Open(dbPath)
	if err != nil {
		t.Fatalf("Open store: %v", err)
	}
	defer store.Close()

	idx, err := indexer.Open(indexPath)
	if err != nil {
		t.Fatalf("Open indexer: %v", err)
	}
	defer idx.Close()

	crw := New(store, idx, NewStaticFetcher(2*time.Second, ""), nil)

	// Switch to allowlist mode
	if err := store.SetFilterMode("allowlist"); err != nil {
		t.Fatalf("SetFilterMode failed: %v", err)
	}

	// Verify golang.org is NOT permitted yet
	permitted, _ := store.IsDomainPermitted("golang.org")
	if permitted {
		t.Fatalf("expected golang.org to be unpermitted initially")
	}

	// Start crawl job for golang.org
	job, err := crw.StartJob(CrawlRequest{
		TargetURL: "https://golang.org",
	})
	if err != nil {
		t.Fatalf("StartJob failed: %v", err)
	}
	if job == nil {
		t.Fatalf("expected job returned")
	}

	// Verify golang.org was auto-added to the universal allowlist
	if allowed, _ := store.IsDomainAllowed("golang.org"); !allowed {
		t.Fatalf("expected golang.org to be auto-added to allowlist")
	}

	// Verify domain is now permitted under allowlist mode
	permittedNow, _ := store.IsDomainPermitted("golang.org")
	if !permittedNow {
		t.Fatalf("expected golang.org to now be permitted")
	}
}
