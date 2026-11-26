package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"auraseek/internal/crawler"
	"auraseek/internal/indexer"
	"auraseek/internal/storage"
)

func TestStatsEndpointsIncludeDBSizeAndDataUsage(t *testing.T) {
	tempDir := t.TempDir()
	dbPath := filepath.Join(tempDir, "crawler.db")
	indexPath := filepath.Join(tempDir, "index")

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

	staticFetcher := crawler.NewStaticFetcher(5*time.Second, "")
	crw := crawler.New(store, idx, staticFetcher, nil)
	server := NewServer(idx, crw, store)
	mux := http.NewServeMux()
	server.RegisterRoutes(mux)

	// Simulate data usage
	_, _ = store.RecordDataUsage(1048576 * 2) // 2 MB

	// 1. Test /api/stats
	req := httptest.NewRequest(http.MethodGet, "/api/stats", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", rec.Code)
	}

	var statsResp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &statsResp); err != nil {
		t.Fatalf("failed to decode /api/stats: %v", err)
	}

	if _, ok := statsResp["db_size_bytes"]; !ok {
		t.Fatalf("expected db_size_bytes in /api/stats response")
	}
	if _, ok := statsResp["data_usage_bytes"]; !ok {
		t.Fatalf("expected data_usage_bytes in /api/stats response")
	}
	if statsResp["data_usage_formatted"] != "2.0 MB" {
		t.Fatalf("expected 2.0 MB data_usage_formatted, got %v", statsResp["data_usage_formatted"])
	}

	// 2. Test /api/crawl/status
	reqStatus := httptest.NewRequest(http.MethodGet, "/api/crawl/status", nil)
	recStatus := httptest.NewRecorder()
	mux.ServeHTTP(recStatus, reqStatus)

	if recStatus.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", recStatus.Code)
	}

	var statusResp struct {
		Stats map[string]any `json:"stats"`
	}
	if err := json.Unmarshal(recStatus.Body.Bytes(), &statusResp); err != nil {
		t.Fatalf("failed to decode /api/crawl/status: %v", err)
	}

	if _, ok := statusResp.Stats["db_size_bytes"]; !ok {
		t.Fatalf("expected db_size_bytes in /api/crawl/status stats")
	}
	if _, ok := statusResp.Stats["data_usage_bytes"]; !ok {
		t.Fatalf("expected data_usage_bytes in /api/crawl/status stats")
	}
}

func TestBlocklistAndDiscoveredEndpoints(t *testing.T) {
	tempDir := t.TempDir()
	dbPath := filepath.Join(tempDir, "crawler_blocklist.db")
	indexPath := filepath.Join(tempDir, "index_blocklist")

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

	staticFetcher := crawler.NewStaticFetcher(5*time.Second, "")
	crw := crawler.New(store, idx, staticFetcher, nil)
	server := NewServer(idx, crw, store)
	mux := http.NewServeMux()
	server.RegisterRoutes(mux)

	// Seed discovered domain
	_, _ = store.RecordDiscoveredDomain("spammynetwork.com", "target.com", "uncrawled")

	// 1. Add to blocklist via API
	body := strings.NewReader(`{"domain": "spammynetwork.com", "reason": "unwanted spam"}`)
	reqAdd := httptest.NewRequest(http.MethodPost, "/api/blocklist/add", body)
	recAdd := httptest.NewRecorder()
	mux.ServeHTTP(recAdd, reqAdd)

	if recAdd.Code != http.StatusOK {
		t.Fatalf("expected 200 OK from /api/blocklist/add, got %d: %s", recAdd.Code, recAdd.Body.String())
	}

	// 2. Query blocklist
	reqList := httptest.NewRequest(http.MethodGet, "/api/blocklist", nil)
	recList := httptest.NewRecorder()
	mux.ServeHTTP(recList, reqList)

	var listResp struct {
		Blocklist []storage.BlocklistEntry `json:"blocklist"`
		Count     int                      `json:"count"`
	}
	_ = json.Unmarshal(recList.Body.Bytes(), &listResp)
	if listResp.Count != 1 || listResp.Blocklist[0].Domain != "spammynetwork.com" {
		t.Fatalf("expected spammynetwork.com in blocklist, got %+v", listResp)
	}

	// 3. Query discovered domains - status should be "blocked"
	reqDisc := httptest.NewRequest(http.MethodGet, "/api/domains/discovered?status=blocked", nil)
	recDisc := httptest.NewRecorder()
	mux.ServeHTTP(recDisc, reqDisc)

	var discResp struct {
		Domains []storage.DiscoveredDomain `json:"domains"`
		Counts  map[string]int             `json:"counts"`
	}
	_ = json.Unmarshal(recDisc.Body.Bytes(), &discResp)
	if len(discResp.Domains) != 1 || discResp.Domains[0].Status != "blocked" {
		t.Fatalf("expected domain to have blocked status, got %+v", discResp)
	}

	// 4. Remove from blocklist
	bodyRem := strings.NewReader(`{"domain": "spammynetwork.com"}`)
	reqRem := httptest.NewRequest(http.MethodPost, "/api/blocklist/remove", bodyRem)
	recRem := httptest.NewRecorder()
	mux.ServeHTTP(recRem, reqRem)

	if recRem.Code != http.StatusOK {
		t.Fatalf("expected 200 OK from /api/blocklist/remove, got %d", recRem.Code)
	}
}

func TestAllowlistAndFilterModeEndpoints(t *testing.T) {
	tempDir := t.TempDir()
	dbPath := filepath.Join(tempDir, "crawler_allowlist.db")
	indexPath := filepath.Join(tempDir, "index_allowlist")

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

	staticFetcher := crawler.NewStaticFetcher(5*time.Second, "")
	crw := crawler.New(store, idx, staticFetcher, nil)
	server := NewServer(idx, crw, store)
	mux := http.NewServeMux()
	server.RegisterRoutes(mux)

	// 1. Initial filter-mode should be "blocklist"
	reqMode := httptest.NewRequest(http.MethodGet, "/api/filter-mode", nil)
	recMode := httptest.NewRecorder()
	mux.ServeHTTP(recMode, reqMode)
	if recMode.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", recMode.Code)
	}
	var modeResp struct {
		Mode string `json:"mode"`
	}
	_ = json.Unmarshal(recMode.Body.Bytes(), &modeResp)
	if modeResp.Mode != "blocklist" {
		t.Fatalf("expected default mode 'blocklist', got %s", modeResp.Mode)
	}

	// 2. Add domain to allowlist
	bodyAdd := strings.NewReader(`{"domain": "trusted.org", "notes": "whitelisted domain"}`)
	reqAdd := httptest.NewRequest(http.MethodPost, "/api/allowlist/add", bodyAdd)
	recAdd := httptest.NewRecorder()
	mux.ServeHTTP(recAdd, reqAdd)
	if recAdd.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d: %s", recAdd.Code, recAdd.Body.String())
	}

	// 3. Query allowlist
	reqList := httptest.NewRequest(http.MethodGet, "/api/allowlist", nil)
	recList := httptest.NewRecorder()
	mux.ServeHTTP(recList, reqList)
	if recList.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", recList.Code)
	}
	var listResp struct {
		Allowlist []storage.AllowlistEntry `json:"allowlist"`
		Count     int                      `json:"count"`
	}
	_ = json.Unmarshal(recList.Body.Bytes(), &listResp)
	if listResp.Count != 1 || listResp.Allowlist[0].Domain != "trusted.org" {
		t.Fatalf("expected trusted.org in allowlist, got %+v", listResp)
	}

	// 4. Switch mode to allowlist
	bodyMode := strings.NewReader(`{"mode": "allowlist"}`)
	reqSetMode := httptest.NewRequest(http.MethodPost, "/api/filter-mode", bodyMode)
	recSetMode := httptest.NewRecorder()
	mux.ServeHTTP(recSetMode, reqSetMode)
	if recSetMode.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d: %s", recSetMode.Code, recSetMode.Body.String())
	}

	// Verify mode updated
	reqMode2 := httptest.NewRequest(http.MethodGet, "/api/filter-mode", nil)
	recMode2 := httptest.NewRecorder()
	mux.ServeHTTP(recMode2, reqMode2)
	_ = json.Unmarshal(recMode2.Body.Bytes(), &modeResp)
	if modeResp.Mode != "allowlist" {
		t.Fatalf("expected mode 'allowlist', got %s", modeResp.Mode)
	}

	// 5. Bulk add to allowlist
	bodyBulk := strings.NewReader(`{"domains": ["a.com", "b.com"], "notes": "bulk add"}`)
	reqBulk := httptest.NewRequest(http.MethodPost, "/api/allowlist/bulk-add", bodyBulk)
	recBulk := httptest.NewRecorder()
	mux.ServeHTTP(recBulk, reqBulk)
	if recBulk.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d: %s", recBulk.Code, recBulk.Body.String())
	}

	// 6. Remove domain from allowlist
	bodyRem := strings.NewReader(`{"domain": "trusted.org"}`)
	reqRem := httptest.NewRequest(http.MethodPost, "/api/allowlist/remove", bodyRem)
	recRem := httptest.NewRecorder()
	mux.ServeHTTP(recRem, reqRem)
	if recRem.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", recRem.Code)
	}
}

func TestPageRankAndIconEndpoints(t *testing.T) {
	tempDir := t.TempDir()
	dbPath := filepath.Join(tempDir, "crawler_pagerank.db")
	indexPath := filepath.Join(tempDir, "index_pagerank")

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

	staticFetcher := crawler.NewStaticFetcher(5*time.Second, "")
	crw := crawler.New(store, idx, staticFetcher, nil)
	server := NewServer(idx, crw, store)
	mux := http.NewServeMux()
	server.RegisterRoutes(mux)

	// 1. Recompute PageRank endpoint
	reqPR := httptest.NewRequest(http.MethodPost, "/api/pagerank/recompute", nil)
	recPR := httptest.NewRecorder()
	mux.ServeHTTP(recPR, reqPR)
	if recPR.Code != http.StatusOK {
		t.Fatalf("expected 200 OK from /api/pagerank/recompute, got %d", recPR.Code)
	}

	// 2. Query PageRank endpoint
	reqGetPR := httptest.NewRequest(http.MethodGet, "/api/pagerank", nil)
	recGetPR := httptest.NewRecorder()
	mux.ServeHTTP(recGetPR, reqGetPR)
	if recGetPR.Code != http.StatusOK {
		t.Fatalf("expected 200 OK from /api/pagerank, got %d", recGetPR.Code)
	}

	// 3. Fallback SVG Icon endpoint
	reqIcon := httptest.NewRequest(http.MethodGet, "/api/icon?domain=nonexistent-test-domain.xyz", nil)
	recIcon := httptest.NewRecorder()
	mux.ServeHTTP(recIcon, reqIcon)
	if recIcon.Code != http.StatusOK {
		t.Fatalf("expected 200 OK from /api/icon, got %d", recIcon.Code)
	}
	if recIcon.Header().Get("Content-Type") != "image/svg+xml" {
		t.Fatalf("expected image/svg+xml fallback icon, got %s", recIcon.Header().Get("Content-Type"))
	}

	// 4. Version endpoint
	reqVer := httptest.NewRequest(http.MethodGet, "/api/version", nil)
	recVer := httptest.NewRecorder()
	mux.ServeHTTP(recVer, reqVer)
	if recVer.Code != http.StatusOK {
		t.Fatalf("expected 200 OK from /api/version, got %d", recVer.Code)
	}

	var verData map[string]string
	if err := json.Unmarshal(recVer.Body.Bytes(), &verData); err != nil {
		t.Fatalf("failed to decode version json: %v", err)
	}
	if verData["version"] == "" {
		t.Errorf("expected version field in /api/version response")
	}
}
