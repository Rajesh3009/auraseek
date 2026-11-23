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

func TestUniversalBlocklistAndFiltering(t *testing.T) {
	tempDir := t.TempDir()
	dbPath := filepath.Join(tempDir, "test_blocklist.db")

	store, err := Open(dbPath)
	if err != nil {
		t.Fatalf("failed to open storage: %v", err)
	}
	defer store.Close()

	// 1. Initial blocklist should be empty
	list, err := store.ListBlocklist()
	if err != nil {
		t.Fatalf("ListBlocklist failed: %v", err)
	}
	if len(list) != 0 {
		t.Fatalf("expected empty blocklist, got %d", len(list))
	}

	// 2. Add domain to blocklist
	err = store.AddToBlocklist("doubleclick.net", "tracker")
	if err != nil {
		t.Fatalf("AddToBlocklist failed: %v", err)
	}

	// Check exact match
	blocked, err := store.IsDomainBlocked("doubleclick.net")
	if err != nil || !blocked {
		t.Fatalf("expected doubleclick.net to be blocked, got blocked=%v, err=%v", blocked, err)
	}

	// Check subdomain match
	blockedSub, err := store.IsDomainBlocked("ads.secure.doubleclick.net")
	if err != nil || !blockedSub {
		t.Fatalf("expected ads.secure.doubleclick.net to be blocked by parent rule, got %v", blockedSub)
	}

	// Check unrelated domain
	blockedOther, err := store.IsDomainBlocked("golang.org")
	if err != nil || blockedOther {
		t.Fatalf("expected golang.org to NOT be blocked, got %v", blockedOther)
	}

	// 3. Test Discovered Domains Filtering & Sorting
	_, _ = store.RecordDiscoveredDomain("alpha.com", "source.com", "uncrawled")
	_, _ = store.RecordDiscoveredDomain("beta.com", "source.com", "uncrawled")
	// Add 3 inbound citations to beta.com
	_, _ = store.RecordDiscoveredDomain("beta.com", "source2.com", "")
	_, _ = store.RecordDiscoveredDomain("beta.com", "source3.com", "")
	_, _ = store.RecordDiscoveredDomain("gamma.com", "source.com", "crawled")

	// Filter by status=uncrawled, sort=inbound desc
	filtered, counts, err := store.ListDiscoveredDomainsFiltered("inbound", "desc", "uncrawled", "")
	if err != nil {
		t.Fatalf("ListDiscoveredDomainsFiltered failed: %v", err)
	}
	if len(filtered) != 2 {
		t.Fatalf("expected 2 uncrawled domains, got %d", len(filtered))
	}
	// beta.com has 3 inbound, alpha.com has 1 inbound
	if filtered[0].Domain != "beta.com" || filtered[1].Domain != "alpha.com" {
		t.Fatalf("expected beta.com first then alpha.com, got %s, %s", filtered[0].Domain, filtered[1].Domain)
	}
	if counts["uncrawled"] != 2 || counts["crawled"] != 1 {
		t.Fatalf("unexpected counts: %+v", counts)
	}

	// 4. Test RemoveFromBlocklist
	err = store.RemoveFromBlocklist("doubleclick.net")
	if err != nil {
		t.Fatalf("RemoveFromBlocklist failed: %v", err)
	}
	blockedAfter, _ := store.IsDomainBlocked("doubleclick.net")
	if blockedAfter {
		t.Fatalf("expected doubleclick.net to no longer be blocked")
	}
}
