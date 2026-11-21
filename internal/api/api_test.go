package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"search_engine_go/internal/crawler"
	"search_engine_go/internal/indexer"
	"search_engine_go/internal/storage"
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
