# 🔍 AuraSeek Web Engine

**Current Version:** `v1.1.1`

A fast, lightweight, self-contained search engine written in Go with an embedded Astro Multi-Page Application (MPA) frontend, shipped as a single binary with zero external database dependencies.

## ✨ Features

- **Single Binary Distribution**: The backend server, BM25 indexing engine, and Astro MPA frontend (`/` search and `/admin` crawler dashboard) compile into a single executable via `//go:embed`.
- **Pure-Go BM25 Indexing**: Powered by [Bluge](https://github.com/blugelabs/bluge) with BM25 relevance scoring, multi-field matching, snippet generation, and memory-mapped segment files. Zero CGO required.
- **Hybrid Site Crawler**:
  - **Static Fetcher**: High-speed standard HTTP client for standard server-rendered HTML pages.
  - **Dynamic Fetcher**: Chrome DevTools Protocol (CDP) headless browser automation via [chromedp](https://github.com/chromedp/chromedp) for client-rendered JavaScript SPAs (React, Vue, Svelte).
  - **Automatic SPA Fallback**: Automatically invokes the headless browser when static fetching detects an empty SPA mount root.
- **Content Cleaning Pipeline**: Readability DOM parser that strips boilerplate (`<script>`, `<style>`, `<nav>`, `<footer>`, ads, cookie banners) to index only primary article and documentation text.
- **Persistent Crawl Queue & Visited State**: Embedded `bbolt` database to maintain crawl queues, visited hashes, and crawl job histories across restarts.
- **Astro MPA UI Built with `pnpm`**: Zero client framework bloat, fast search UX, real-time crawler progress monitoring, and pagination.

---

## 🏗️ Architecture

```
auraseek/
├── cmd/
│   └── server/          # Entrypoint (CLI flags, server lifecycle)
├── internal/
│   ├── api/             # REST API (/api/search, /api/crawl, /api/stats)
│   ├── cli/             # Multi-command CLI, service daemon, self-updater
│   ├── crawler/         # Orchestrator, static fetcher, and chromedp dynamic fetcher
│   ├── extractor/       # HTML parser, DOM cleaning, and internal link discovery
│   ├── indexer/         # Bluge index manager, BM25 search, snippet highlighter
│   └── storage/         # bbolt persistent queue and crawl job repository
├── ui/                  # Astro MPA (managed with pnpm)
│   ├── src/
│   │   ├── pages/index.astro   # Search interface
│   │   ├── pages/admin.astro   # Crawl management dashboard
│   │   └── layouts/Layout.astro
│   ├── embed.go         # //go:embed all:dist
│   └── astro.config.mjs
├── docs/adr/            # Architecture Decision Records (0001 - 0015)
├── GLOSSARY.md          # Canonical domain model
├── build.ps1            # Windows PowerShell build script
└── Makefile             # Linux/macOS build script
```

---

## 🚀 Quick Start

### Prerequisites
- [Go](https://go.dev/dl/) 1.22+
- [Node.js](https://nodejs.org/) & [pnpm](https://pnpm.io/) (`pnpm -v`)
- Google Chrome or Microsoft Edge (only needed if using dynamic JS crawling)

### 1. Build the Single Binary

**On Windows (PowerShell):**
```powershell
.\build.ps1
```

**On Linux / macOS:**
```bash
make build
```

This will:
1. Build the Astro static frontend with `pnpm run build` into `ui/dist/`
2. Compile the Go server embedding `ui/dist/` into `bin/auraseek` (or `bin/auraseek.exe`)

---

### 2. Run the Engine

```powershell
.\bin\auraseek.exe
```

CLI Commands & Options:
```text
Usage:
  auraseek [command] [flags]

Available Commands:
  run            Start the AuraSeek server in foreground (default)
  service        Manage AuraSeek as an OS background service (install, start, stop, status, uninstall)
  update         Check for releases and perform atomic self-update
  uninstall      Remove the OS service and installed binary
  version        Display version and build information
  help           Show help for commands

Run Flags (or when no command is specified):
  -port int           HTTP server listening port (default: 8080)
  -data-dir string    Data directory for Bluge index and bbolt database (default: "./data")
  -no-dynamic         Disable headless browser dynamic rendering (chromedp)

Service Management:
  auraseek service install [-port ...] [-data-dir ...] [-no-dynamic]
  auraseek service start
  auraseek service stop
  auraseek service restart
  auraseek service status
  auraseek service uninstall

Self-Update:
  auraseek update --check
  auraseek update [--version <tag>] [--force]

Uninstallation:
  auraseek uninstall [-y] [--purge-data]
```

Once started:
- 🌐 **Search UI**: [http://localhost:8080/](http://localhost:8080/)
- 🛠️ **Crawler Admin**: [http://localhost:8080/admin/](http://localhost:8080/admin/)

---

## 📡 REST API Reference

### 1. Search the Index
```http
GET /api/search?q={query}&page={page}&limit={limit}
```

**Response:**
```json
{
  "query": "golang",
  "total": 42,
  "page": 1,
  "limit": 10,
  "took_ms": 3,
  "results": [
    {
      "url": "https://example.com/docs",
      "title": "Go Documentation",
      "snippet": "Learn how to build <b>golang</b> applications...",
      "score": 1.24,
      "domain": "example.com",
      "crawled_at": "2026-11-19T20:00:00Z"
    }
  ]
}
```

### 2. Start a Crawl Job
```http
POST /api/crawl
Content-Type: application/json

{
  "target_url": "https://go.dev",
  "max_depth": 2,
  "max_pages": 50,
  "rate_limit_ms": 500,
  "render_js": false
}
```

### 3. Check Crawl Status & Jobs
```http
GET /api/crawl/status
```

### 4. Engine Statistics
```http
GET /api/stats
```

---

## 📚 Documentation & ADRs

- [DESIGN.md](file:///D:/Projects/Web/search_engine_go/DESIGN.md): UI design system — colors, typography, spacing, components, and elevation.
- [AGENTS.md](file:///D:/Projects/Web/search_engine_go/AGENTS.md): Contributor/agent guide — build workflow, architecture, OOP conventions, and verification.
- [GLOSSARY.md](file:///D:/Projects/Web/search_engine_go/GLOSSARY.md): System domain terms and language rules.
- [0001-bluge-for-embedded-search-index.md](file:///D:/Projects/Web/search_engine_go/docs/adr/0001-bluge-for-embedded-search-index.md)
- [0002-single-binary-via-embedded-astro.md](file:///D:/Projects/Web/search_engine_go/docs/adr/0002-single-binary-via-embedded-astro.md)
- [0003-hybrid-crawler-strategy.md](file:///D:/Projects/Web/search_engine_go/docs/adr/0003-hybrid-crawler-strategy.md)
- [0004-chromedp-for-dynamic-fetching.md](file:///D:/Projects/Web/search_engine_go/docs/adr/0004-chromedp-for-dynamic-fetching.md)
- [0005-readability-content-extraction.md](file:///D:/Projects/Web/search_engine_go/docs/adr/0005-readability-content-extraction.md)
- [0006-persistent-crawl-queue-bbolt.md](file:///D:/Projects/Web/search_engine_go/docs/adr/0006-persistent-crawl-queue-bbolt.md)
- [0007-unified-single-binary-build.md](file:///D:/Projects/Web/search_engine_go/docs/adr/0007-unified-single-binary-build.md)
