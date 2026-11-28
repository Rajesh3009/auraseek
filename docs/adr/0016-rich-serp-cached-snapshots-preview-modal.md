# 0016. Rich SERP, Cached Snapshots, and Preview Modal

Date: 2026-11-28

## Status

Accepted

## Context

AuraSeek provides hybrid crawling, BM25 text search, and image metadata indexing, but the search results page (SERP) presents primarily basic text cards. Users need:
1. The ability to inspect crawled pages even when the remote Target Site is down or slow (Cached Snapshot).
2. Frictionless page inspection without navigating away from the active query (Preview Modal).
3. Visual richness (featured image thumbnails on Result Cards).
4. Rapid domain-level narrowing without manually crafting query syntax (Domain Filter Chips).

## Decisions

### 1. Storage & Delivery of Cached Snapshots
- Retain compressed sanitized HTML in a new bbolt bucket `cached_pages` in `internal/storage/storage.go`.
- Keys: canonical URL hash or exact normalized URL string.
- Content: Gzip-compressed HTML captured during the Extractor stage.
- Expose via endpoint `GET /api/snapshot?url=<encoded_url>`.
- Security: Serve with strict HTTP headers (`Content-Security-Policy: default-src 'none'; style-src 'unsafe-inline'; img-src data: https: http:; script-src 'none'; sandbox allow-same-origin`).

### 2. Preview Modal Architecture
- Add an interactive modal (`rounded-2xl`, complying with `DESIGN.md`).
- Default view: Reader Mode displaying page title, publication date, extracted clean text, and prominent image.
- Secondary tab: Sandboxed `<iframe>` pointing to `/api/snapshot?url=...`.

### 3. Top Interactive Domain Filter Chips
- When search results are returned, aggregate unique domain frequencies.
- Render horizontal scrollable filter pills (`rounded-full`) above the Result Card list: `[All] [example.com (12)] ...`.
- Clicking a chip dynamically filters results in place without a page reload or appends `&domain=...`.

### 4. Right-Aligned Thumbnail on Result Cards
- When an indexed `Page` contains a primary/lead image or OpenGraph `og:image` URL, store `LeadImageURL` in the Bluge document.
- Render thumbnail (`rounded-xl`, `object-cover`, 64x64px mobile / 96x96px desktop) right-aligned beside the snippet on the Result Card.

## Consequences

- Storage size will modestly increase due to gzipped HTML in bbolt; existing purge routines must include the `cached_pages` bucket.
- SERP becomes significantly more informative, interactive, and visually comparable to modern commercial search engines.
