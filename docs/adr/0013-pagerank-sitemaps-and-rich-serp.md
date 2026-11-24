# 0013. PageRank Scoring, Automated Sitemap Ingestion, Path Rules, and Rich SERP Experience

Date: 2026-11-24

## Status

Accepted

## Context

The core crawler and full-text indexer currently operate with basic BM25 text relevance, simple text snippets, and manual BFS crawl discovery. As the search engine scales:
1. Pure text scoring ranks low-authority pages equally with authoritative central domains.
2. Search results lack visual cues (favicons, thumbnails, publication dates, domain aggregations) common in modern search engines.
3. Crawling relying solely on inline `<a href>` extraction can miss deep or dynamic routes that are otherwise comprehensively indexed in a site's `sitemap.xml`.
4. Operators lack path-level scoping controls (e.g. restricting a crawl to `/docs/*` or ignoring `/tag/*`).

## Decision

1. **Domain-Level PageRank Algorithm**:
   - Compute PageRank using power iteration (damping factor 0.85) over the directed `from_domain` → `to_domain` Link Edges already recorded in BoltDB.
   - Persist computed PageRank scores in a BoltDB bucket (`pagerank_scores`).
   - Recompute automatically upon Crawl Job completion or on-demand via a manual button in the Site Graph and Admin dashboards.
   - Blend PageRank with Bleve BM25 scores: `final_score = bm25_score * (1.0 + alpha * pagerank_weight)`.

2. **Server-Side Favicon & Thumbnail Service**:
   - Expose `/api/icon?domain=...` that downloads, caches in BoltDB/disk, and returns domain favicons, with a clean SVG fallback when unavailable.
   - Extract and store OpenGraph image URLs (`og:image`) and metadata in indexed page documents.

3. **Rich SERP & Faceted Filtering**:
   - Redesign `/` search results with rich result cards displaying favicons, URLs, titles, contextual snippets, and optional thumbnail cards.
   - Implement a horizontal segmented filter bar:
     - Media type toggle: `All` vs `Images` (grid view with multi-field search against image `alt`, `title`, and page title).
     - Interactive Domain Pills with dynamic Bleve facet counts.
     - Date range filter (`Anytime`, `Past 24h`, `Past 7d`, `Past Month`).
     - Sort order toggle (`Relevance` vs `Date`).

4. **Automated Sitemap Ingestion**:
   - During Crawl Job initiation, automatically inspect `/robots.txt` (for `Sitemap:` directives) and fetch `/sitemap.xml` / `/sitemap_index.xml`.
   - Parse XML URL entries (`<loc>`) and inject discovered URLs into the pending queue before falling back to regular HTML link extraction.

5. **Path Scoping Rules**:
   - Add "Allowed Paths" and "Excluded Paths" configuration fields supporting glob patterns (`*`, `**`) to Crawl Job creation.
   - Crawler skips queueing or fetching any URL whose path does not match the allowed pattern or matches an excluded pattern.

## Consequences

- Search relevance significantly improves by boosting authoritative, highly-linked domains.
- Search interface gains modern features: visual rich cards, image search, and instant domain/date facets.
- Crawl speed and coverage improve via immediate sitemap ingestion, while operators gain precise control over crawled path segments.
