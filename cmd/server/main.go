package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"search_engine_go/internal/api"
	"search_engine_go/internal/crawler"
	"search_engine_go/internal/indexer"
	"search_engine_go/internal/storage"
	"search_engine_go/ui"
)

func main() {
	port := flag.Int("port", 8080, "HTTP server listening port")
	dataDir := flag.String("data-dir", "./data", "Directory to store Bluge index and bbolt crawler state")
	disableDynamic := flag.Bool("no-dynamic", false, "Disable dynamic headless browser (chromedp)")
	flag.Parse()

	if err := os.MkdirAll(*dataDir, 0755); err != nil {
		log.Fatalf("failed to create data dir %s: %v", *dataDir, err)
	}

	// 1. Initialize bbolt storage
	dbPath := filepath.Join(*dataDir, "crawler.db")
	store, err := storage.Open(dbPath)
	if err != nil {
		log.Fatalf("failed to initialize storage: %v", err)
	}
	defer store.Close()

	// 2. Initialize Bluge search index
	indexPath := filepath.Join(*dataDir, "index")
	idx, err := indexer.Open(indexPath)
	if err != nil {
		log.Fatalf("failed to initialize bluge indexer: %v", err)
	}
	defer idx.Close()

	// 3. Initialize Fetchers
	staticFetcher := crawler.NewStaticFetcher(15*time.Second, "")
	var dynamicFetcher *crawler.DynamicFetcher
	if !*disableDynamic {
		dynamicFetcher = crawler.NewDynamicFetcher(25*time.Second, "")
		defer dynamicFetcher.Close()
	}

	// 4. Initialize Crawler
	crw := crawler.New(store, idx, staticFetcher, dynamicFetcher)

	// 5. Initialize API and HTTP Routing
	apiServer := api.NewServer(idx, crw, store)
	mux := http.NewServeMux()

	// Register API endpoints
	apiServer.RegisterRoutes(mux)

	// Register UI handler for all other routes
	mux.Handle("/", ui.Handler())

	server := &http.Server{
		Addr:         fmt.Sprintf(":%d", *port),
		Handler:      mux,
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 60 * time.Second,
		IdleTimeout:  120 * time.Second,
	}

	// Graceful shutdown channel
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)

	go func() {
		fmt.Println("==================================================")
		fmt.Printf("🔍 GoSearch Engine is running!\n")
		fmt.Printf("🌐 Search Interface : http://localhost:%d/\n", *port)
		fmt.Printf("🛠️  Crawler Admin    : http://localhost:%d/admin/\n", *port)
		fmt.Printf("📦 Storage Path     : %s\n", *dataDir)
		fmt.Printf("🤖 Hybrid Rendering : %v\n", !*disableDynamic)
		fmt.Println("==================================================")

		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("HTTP server error: %v", err)
		}
	}()

	<-stop
	fmt.Println("\nShutting down GoSearch Engine...")

	// Gracefully stop all active crawler jobs before stopping HTTP and closing DB
	if stoppedCount := crw.StopAllJobs(); stoppedCount > 0 {
		fmt.Printf("Stopped %d active crawler jobs.\n", stoppedCount)
		time.Sleep(300 * time.Millisecond) // Allow workers to persist final cancelled state
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Printf("Server forced to shutdown: %v", err)
	}

	fmt.Println("Shutdown complete. Goodbye!")
}
