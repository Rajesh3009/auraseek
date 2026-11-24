# AGENTS.md

Guidance for AI agents working in this repository.

## Project

GoSearch is a self-contained web search engine: a Go backend (Bluge BM25 index + bbolt state + hybrid crawler) with an embedded Astro MPA frontend, shipped as one binary. It crawls Target Sites, extracts clean content, indexes pages and images, and serves a search UI and crawler dashboard.

- Module: `search_engine_go` (Go 1.22+)
- Backend: Go standard library, `net/http` `ServeMux`, no CGO
- Index: `github.com/blugelabs/bluge`
- State: `go.etcd.io/bbolt`
- Dynamic crawl: `github.com/chromedp/chromedp`
- UI: Astro 5 static MPA + Tailwind CSS v4, built with `pnpm`

## Documentation map

| File | Purpose | Update when |
|---|---|---|
| `AGENTS.md` | Agent workflow, architecture map, conventions | Build/test workflow or conventions change |
| `DESIGN.md` | Canonical UI design system (colors, type, spacing, components, elevation) | Any new UI pattern, color role, or component recipe |
| `GLOSSARY.md` | Canonical domain vocabulary and "avoid" terms | A domain concept is added, renamed, or clarified |
| `docs/adr/NNNN-*.md` | Architecture Decision Records | A lasting architectural or dependency decision is made |
| `README.md` | User-facing features, quick start, REST API reference | User-visible behavior, flags, or API changes |

Keep these files consistent with the code. When a change affects two of them, update both in the same change. Prefer durable rationale in ADRs over long code comments.

## Commands

Windows (PowerShell):

```powershell
.\build.ps1                          # build UI, then Go binary -> bin/search-engine.exe
go test ./...
go vet ./...
.\bin\search-engine.exe              # default :8080, data in ./data
```

Linux / macOS:

```bash
make build        # UI + binary -> bin/search-engine
make test         # currently just go test ./...
make run          # build and run
```

Useful flags when running: `-port`, `-data-dir`, `-no-dynamic`.

Targeted work:

```bash
go test ./internal/indexer -run TestDeleteByDomain -v
cd ui && pnpm run build              # must succeed before `go build ./cmd/server`
cd ui && pnpm run dev                # Astro dev server against a running backend :8080
```

**Important:** `ui/dist/` is embedded via `//go:embed all:dist`. A plain `go build` fails or embeds stale UI if `ui/dist` does not exist. Run `pnpm run build` (or `make build-ui`) first. `ui/dist`, `ui/node_modules`, `bin`, and `data` are gitignored — never commit them.

## Layout

```
cmd/server/            entrypoint: flags, dependency wiring, graceful shutdown
internal/api/          HTTP handlers and JSON responses, route registration
internal/crawler/      job orchestration, static/dynamic fetchers, sitemap ingestion
internal/extractor/    HTML parsing, boilerplate removal, links/images/metadata
internal/indexer/      Bluge index writes, BM25 search, snippets, domain purge
internal/storage/      bbolt queues, jobs, graph, lists, metrics, PageRank, favicons
ui/embed.go            embeds ui/dist and serves Astro MPA routes
ui/src/pages/          index, admin, graph, domains
ui/src/layouts/        shared Layout.astro
docs/adr/              Architecture Decision Records (read relevant ones first)
DESIGN.md              canonical UI design system (read before any UI change)
GLOSSARY.md            canonical domain vocabulary
```

Data flow: API/UI -> `crawler` -> `fetcher` -> `extractor` -> `indexer` (content) and `storage` (queue/jobs/graph/metrics).

## OOP concepts in the Go codebase (OOPs)

Go has no classes or inheritance. This project applies object-oriented principles through **structs, methods, interfaces, encapsulation, and composition**. Follow the same model when adding code.

- **Encapsulation:** each service owns its state and exposes behavior through methods. `storage.Store` hides `*bolt.DB`; `indexer.Indexer` hides `*bluge.Writer` and its `sync.RWMutex`; `crawler.Crawler` hides its collaborators and active-job map. External packages must not reach into private fields.
- **Constructors:** use `storage.Open(path)`, `indexer.Open(path)`, `crawler.New(...)`, `api.NewServer(...)`, and `NewStaticFetcher`/`NewDynamicFetcher`. Persistent resources use `Open`/`Close`; in-memory services use `New`. Return a fully initialized value instead of exposing struct literals.
- **Abstraction and polymorphism:** `crawler.Fetcher` defines `Fetch(ctx, url) (*FetchResult, error)`; `StaticFetcher` and `DynamicFetcher` implement it. `Crawler` currently holds concrete fetchers because static fetching also exposes `FetchWithUserAgent` and SPA fallback. Keep the interface contract stable and extend it deliberately rather than bypassing it.
- **Composition over inheritance:** `Crawler` composes Store, Indexer, and fetchers; `api.Server` composes Indexer, Crawler, and Store. Add behavior by composing existing collaborators, not by duplicating persistence or crawling logic.
- **Single responsibility / layering:** each `internal/` package owns one concern — API translates HTTP, Crawler orchestrates, Extractor parses, Indexer ranks, Storage persists. Dependencies point downward; `storage` must not import `api` or `crawler`.
- **Methods express behavior:** exported methods are verbs (`StartJob`, `StopJobsForDomain`, `IndexPage`, `DeleteByDomain`); helpers such as `generateSnippet`, `isAllowedPath`, and `writeJSON` stay package-private.
- **Data objects stay data-only:** `CrawlRequest`, `SearchOptions`, `IndexedPage`, `CrawlJob`, and API request structs carry fields and JSON tags, not business rules. Validate in the owning service (`StartJob`) or handler.
- **Dependency injection:** `cmd/server/main.go` wires concrete implementations; tests build the same collaborators with `t.TempDir()`. No package-level singletons or DB access in `init()`.
- **Concurrency invariants belong to the object:** the type that owns mutable state owns the mutex that protects it. Callers should not need to know which lock guards which field.

## Conventions

- **Language:** use the terms and "Avoid" lists in `GLOSSARY.md` in code, comments, UI copy, and docs. E.g. Target Site, Page, Crawl Job, Fetcher, Extractor, Universal Blocklist/Allowlist, Result Card.
- **Go style:** standard `gofmt`; exported types/functions get short doc comments only where the name is not self-evident. Wrap errors with context: `fmt.Errorf("...: %w", err)`.
- **Concurrency:** indexer and crawler state are mutex-protected. Do not call store/indexer methods while holding unrelated locks where it can be avoided. Background goroutines must respect `context.Context` cancellation.
- **HTTP:** register routes in `api.Server.RegisterRoutes` using method-prefixed patterns (`"GET /api/..."`); respond with `writeJSON`. Keep handler JSON keys and struct tags in `snake_case`. New user-visible API changes should be reflected in `README.md`.
- **Storage:** bbolt buckets are declared at the top of `internal/storage/storage.go`; add new buckets there and create them in `Open`. Keep values JSON-encoded unless they are numeric counters.
- **Index schema:** page docs use `doc_type=page`; image docs use `doc_type=image` and IDs `img:<imageURL>:<pageURL>`. Add fields in `IndexPage`/`IndexImage` and read them in both search paths. Domain matching must remain case-insensitive.
- **Boundaries and caps:** honor the Universal Blocklist/Allowlist and Filter Mode before queueing or fetching. `StartJob` clamps depth, pages, concurrency (max 10), timeout (max 60s), and discovered-domain limits — preserve these guards.
- **UI:** static Astro pages, Tailwind utility classes, inline `<script is:inline>`/page scripts calling the JSON API. No client framework. Support light/dark styles (`dark:` variants) and keep navigation in `Layout.astro`.
- **UI design consistency:** read `DESIGN.md` before changing any page. Use its documented tokens and recipes instead of ad-hoc values:
  - Pair every light utility with a `dark:` counterpart; test both themes.
  - Cards/modals use `rounded-2xl`; buttons/inputs use `rounded-xl`; pills and the hero search bar use `rounded-full`.
  - Page content uses `max-w-6xl mx-auto px-4 sm:px-6`; spacing follows the 4px scale (`gap-2`/`3`/`4`, `p-4`/`5`/`6`).
  - Semantic tones are fixed: blue = primary/info, emerald = success, amber = warning, rose = danger. Do not use them decoratively.
  - Keep the status → tone mapping in `DESIGN.md` stable across Admin, Domains, Graph, and result cards.
  - Use `focus:outline-hidden focus:ring-2`; never `focus:outline-none`. Icon-only controls need `aria-label`.
  - Do not hard-code hex classes (`bg-[#...]`), invent radii/shadows, or use "blacklist"/"whitelist" in UI copy.
  - Reuse the component recipes in `DESIGN.md` (buttons, inputs, badges, tables, modals, toasts) instead of creating one-off styles.
- **Tests:** use `testing` with `t.TempDir()` for storage/indexer fixtures and `httptest` for handlers. Prefer testing exported behavior; avoid network calls in tests.
- **Documentation:** keep comments short and behavioral. Put architectural rationale in `docs/adr/`, visual decisions in `DESIGN.md`, domain terms in `GLOSSARY.md`, and user-facing changes in `README.md`. Add package/exported doc comments where the contract is not obvious.

## Verification

Before finishing a change:

1. `gofmt -w` on edited Go files
2. `go vet ./...`
3. `go test ./...`
4. `cd ui && pnpm run build` when UI or embedded assets changed
5. `go build ./cmd/server` (or the project build script) to confirm the embed still compiles
6. **UI audit** for any UI change: check both themes, the 360px/768px/1280px layouts, the status→tone mapping, focus rings, and that the markup uses only `DESIGN.md` recipes (no invalid Tailwind classes or hex literals).

## Decision records

Architecture choices are documented in `docs/adr/0001`–`0013` (index choice, single binary/embed, hybrid crawler, chromedp, extraction, bbolt queue, Tailwind v4, image search, site graph, blocklist/discovered domains, allowlist/filter modes, PageRank/sitemaps/rich SERP). Read the relevant ADR before changing those areas; add a new numbered ADR when making a comparable architectural decision.
