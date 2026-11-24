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

func TestUniversalAllowlistAndFilterModes(t *testing.T) {
	tempDir := t.TempDir()
	dbPath := filepath.Join(tempDir, "test_allowlist.db")

	store, err := Open(dbPath)
	if err != nil {
		t.Fatalf("failed to open storage: %v", err)
	}
	defer store.Close()

	// 1. Initial filter mode should default to "blocklist"
	mode, err := store.GetFilterMode()
	if err != nil {
		t.Fatalf("GetFilterMode failed: %v", err)
	}
	if mode != "blocklist" {
		t.Fatalf("expected default mode 'blocklist', got %s", mode)
	}

	// 2. In blocklist mode, unlisted domain is permitted
	permitted, err := store.IsDomainPermitted("golang.org")
	if err != nil || !permitted {
		t.Fatalf("expected golang.org permitted under blocklist mode, got %v", permitted)
	}

	// 3. Add to blocklist -> now forbidden
	_ = store.AddToBlocklist("spam.com", "spam")
	permittedSpam, _ := store.IsDomainPermitted("spam.com")
	if permittedSpam {
		t.Fatalf("expected spam.com to NOT be permitted under blocklist mode")
	}

	// 4. Switch to allowlist mode
	err = store.SetFilterMode("allowlist")
	if err != nil {
		t.Fatalf("SetFilterMode failed: %v", err)
	}
	mode, _ = store.GetFilterMode()
	if mode != "allowlist" {
		t.Fatalf("expected mode 'allowlist', got %s", mode)
	}

	// Under allowlist mode, unlisted domain is NOT permitted
	permittedUnlisted, _ := store.IsDomainPermitted("golang.org")
	if permittedUnlisted {
		t.Fatalf("expected unlisted golang.org to NOT be permitted under allowlist mode")
	}

	// 5. Add to allowlist
	err = store.AddToAllowlist("golang.org", "official site")
	if err != nil {
		t.Fatalf("AddToAllowlist failed: %v", err)
	}

	// Now permitted, and subdomain should inherit
	permittedAllowed, _ := store.IsDomainPermitted("golang.org")
	if !permittedAllowed {
		t.Fatalf("expected golang.org to be permitted after adding to allowlist")
	}

	permittedSub, _ := store.IsDomainPermitted("docs.golang.org")
	if !permittedSub {
		t.Fatalf("expected docs.golang.org to inherit permission from parent allowlist entry")
	}

	// Query allowlist registry
	allowlist, err := store.ListAllowlist()
	if err != nil {
		t.Fatalf("ListAllowlist failed: %v", err)
	}
	if len(allowlist) != 1 || allowlist[0].Domain != "golang.org" {
		t.Fatalf("expected golang.org in allowlist, got %+v", allowlist)
	}

	// 6. Remove from allowlist
	err = store.RemoveFromAllowlist("golang.org")
	if err != nil {
		t.Fatalf("RemoveFromAllowlist failed: %v", err)
	}
	permittedAfterRemove, _ := store.IsDomainPermitted("golang.org")
	if permittedAfterRemove {
		t.Fatalf("expected golang.org to no longer be permitted after removal from allowlist")
	}
}

func TestPageRankAndFaviconStorage(t *testing.T) {
	tempDir := t.TempDir()
	dbPath := filepath.Join(tempDir, "test_pagerank.db")

	store, err := Open(dbPath)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer store.Close()

	// 1. Record directed edges:
	// a.com -> b.com (weight 3)
	// c.com -> b.com (weight 2)
	// b.com -> c.com (weight 1)
	_ = store.RecordEdge("a.com", "b.com")
	_ = store.RecordEdge("a.com", "b.com")
	_ = store.RecordEdge("a.com", "b.com")
	_ = store.RecordEdge("c.com", "b.com")
	_ = store.RecordEdge("c.com", "b.com")
	_ = store.RecordEdge("b.com", "c.com")

	scores, took, err := store.ComputePageRank()
	if err != nil {
		t.Fatalf("ComputePageRank failed: %v", err)
	}
	if took < 0 {
		t.Fatalf("invalid took duration: %v", took)
	}

	// b.com has incoming links from both a.com and c.com, so it should have the highest PageRank (1.0)
	if scores["b.com"] < scores["a.com"] {
		t.Fatalf("expected b.com PageRank (%f) >= a.com (%f)", scores["b.com"], scores["a.com"])
	}
	if scores["b.com"] != 1.0 {
		t.Fatalf("expected maximum PageRank for b.com to be normalized to 1.0, got %f", scores["b.com"])
	}

	// Test GetPageRank
	prB := store.GetPageRank("b.com")
	if prB != 1.0 {
		t.Fatalf("GetPageRank(b.com) = %f, expected 1.0", prB)
	}
	prSub := store.GetPageRank("api.b.com")
	if prSub != 1.0 {
		t.Fatalf("GetPageRank(api.b.com) should inherit parent domain rank, got %f", prSub)
	}

	// 2. Test Favicon storage & retrieval
	fakeIcon := []byte{0x00, 0x00, 0x01, 0x00}
	err = store.SaveFavicon("b.com", fakeIcon, "image/x-icon")
	if err != nil {
		t.Fatalf("SaveFavicon failed: %v", err)
	}

	data, cType, found := store.GetFavicon("b.com")
	if !found || len(data) != len(fakeIcon) || cType != "image/x-icon" {
		t.Fatalf("GetFavicon failed, found=%v, len=%d, cType=%s", found, len(data), cType)
	}
}
