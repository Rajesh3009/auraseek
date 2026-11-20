package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"search_engine_go/internal/crawler"
	"search_engine_go/internal/indexer"
	"search_engine_go/internal/storage"
)

type Server struct {
	indexer *indexer.Indexer
	crawler *crawler.Crawler
	store   *storage.Store
}

func NewServer(idx *indexer.Indexer, crw *crawler.Crawler, st *storage.Store) *Server {
	return &Server{
		indexer: idx,
		crawler: crw,
		store:   st,
	}
}

func (s *Server) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/search", s.handleSearch)
	mux.HandleFunc("POST /api/crawl", s.handleStartCrawl)
	mux.HandleFunc("GET /api/crawl/status", s.handleCrawlStatus)
	mux.HandleFunc("GET /api/stats", s.handleStats)
	mux.HandleFunc("GET /api/graph", s.handleGraph)
	mux.HandleFunc("GET /api/recent", s.handleRecent)
}

func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("q")
	searchType := strings.ToLower(r.URL.Query().Get("type"))
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))

	var resp *indexer.SearchResponse
	var err error

	if searchType == "image" || searchType == "images" {
		resp, err = s.indexer.SearchImages(r.Context(), q, page, limit)
	} else {
		resp, err = s.indexer.Search(r.Context(), q, page, limit)
	}

	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleStartCrawl(w http.ResponseWriter, r *http.Request) {
	var req crawler.CrawlRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}

	job, err := s.crawler.StartJob(req)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusAccepted, job)
}

func (s *Server) handleCrawlStatus(w http.ResponseWriter, r *http.Request) {
	jobs, err := s.store.ListJobs()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	totalPages, _ := s.indexer.TotalPages(r.Context())
	totalImages, _ := s.indexer.TotalImages(r.Context())
	activeCount := s.crawler.ActiveJobsCount()

	writeJSON(w, http.StatusOK, map[string]any{
		"jobs": jobs,
		"stats": map[string]any{
			"indexed_pages":  totalPages,
			"indexed_images": totalImages,
			"active_jobs":    activeCount,
		},
	})
}

func (s *Server) handleStats(w http.ResponseWriter, r *http.Request) {
	totalPages, err := s.indexer.TotalPages(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	totalImages, _ := s.indexer.TotalImages(r.Context())

	writeJSON(w, http.StatusOK, map[string]any{
		"indexed_pages":  totalPages,
		"indexed_images": totalImages,
		"active_jobs":    s.crawler.ActiveJobsCount(),
	})
}

func (s *Server) handleGraph(w http.ResponseWriter, r *http.Request) {
	graph, err := s.store.GetGraph()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, graph)
}

func (s *Server) handleRecent(w http.ResponseWriter, r *http.Request) {
	pageLimit := 8
	imageLimit := 12
	if p := r.URL.Query().Get("page_limit"); p != "" {
		if n, err := strconv.Atoi(p); err == nil && n > 0 && n <= 50 {
			pageLimit = n
		}
	}
	if img := r.URL.Query().Get("image_limit"); img != "" {
		if n, err := strconv.Atoi(img); err == nil && n > 0 && n <= 50 {
			imageLimit = n
		}
	}

	pages, images, err := s.indexer.GetRecent(r.Context(), pageLimit, imageLimit)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"pages":  pages,
		"images": images,
	})
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}
