package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"auraseek/internal/api"
	"auraseek/internal/cli"
	"auraseek/internal/crawler"
	"auraseek/internal/indexer"
	"auraseek/internal/logger"
	"auraseek/internal/storage"
	"auraseek/ui"
)

func main() {
	// Direct standard log output to logger.Hub ring buffer + stdout
	log.SetOutput(logger.GetHub())

	c := cli.New()
	c.StartServerFn = startServer

	if err := c.Execute(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

func startServer(opts cli.ServerOptions) error {
	if err := os.MkdirAll(opts.DataDir, 0755); err != nil {
		return fmt.Errorf("failed to create data dir %s: %w", opts.DataDir, err)
	}

	// 1. Initialize bbolt storage
	dbPath := filepath.Join(opts.DataDir, "crawler.db")
	store, err := storage.Open(dbPath)
	if err != nil {
		return fmt.Errorf("failed to initialize storage: %w", err)
	}
	defer store.Close()

	// 2. Initialize Bluge search index
	indexPath := filepath.Join(opts.DataDir, "index")
	idx, err := indexer.Open(indexPath)
	if err != nil {
		return fmt.Errorf("failed to initialize bluge indexer: %w", err)
	}
	defer idx.Close()

	// 3. Initialize Fetchers
	staticFetcher := crawler.NewStaticFetcher(15*time.Second, "")
	var dynamicFetcher *crawler.DynamicFetcher
	if !opts.DisableDynamic {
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
		Addr:         fmt.Sprintf(":%d", opts.Port),
		Handler:      mux,
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 60 * time.Second,
		IdleTimeout:  120 * time.Second,
	}

	// Graceful shutdown channel
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)

	serverErrCh := make(chan error, 1)
	go func() {
		fmt.Println("==================================================")
		fmt.Printf("🔍 AuraSeek Web Engine (%s) is running!\n", cli.Version)
		fmt.Printf("🌐 Search Interface : http://localhost:%d/\n", opts.Port)
		fmt.Printf("🛠️  Crawler Admin    : http://localhost:%d/admin/\n", opts.Port)
		fmt.Printf("📦 Storage Path     : %s\n", opts.DataDir)
		fmt.Printf("🤖 Hybrid Rendering : %v\n", !opts.DisableDynamic)
		fmt.Println("==================================================")

		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			serverErrCh <- err
		}
	}()

	select {
	case err := <-serverErrCh:
		return fmt.Errorf("HTTP server error: %w", err)
	case <-stop:
		fmt.Println("\nShutting down GoSearch Engine...")
	}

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
	return nil
}
