# 0017. Recrawl Policies and Conditional Polling

Date: 2026-12-03

## Status

Accepted

## Context

AuraSeek currently requires manual Crawl Job submission to refresh indexed Pages. Over time, Target Sites update content or publish new pages. Re-crawling everything blindly wastes bandwidth, CPU, and Bluge write cycles.

## Decisions

1. **Recrawl Policies (`recrawl_policies` bbolt bucket)**:
   - Each policy is keyed by Target Site URL/domain and stores `interval_hours` (presets: `6`, `12`, `24`, `168` [7d], `720` [30d]), `enabled`, `last_run_at`, `next_run_at`, and crawl options (`max_depth`, `max_pages`, `render_js`, etc.).
   - A lightweight background scheduler in `crawler.Crawler` ticks every 60 seconds, checking for due policies (`next_run_at <= now`).
   - **Overlap Prevention**: If a Crawl Job for the same Target Site is already active, the scheduler skips launching a duplicate and advances `next_run_at`.

2. **Conditional HTTP Polling (`page_http_meta` bbolt bucket)**:
   - Store `etag` and `last_modified` per crawled URL.
   - `StaticFetcher` sends `If-None-Match` and `If-Modified-Since` headers when cached metadata exists.
   - On `304 Not Modified`, the Crawler skips extraction, snapshot compression, and Bluge re-indexing.

3. **API & Admin UI**:
   - Endpoints: `GET /api/recrawl-policies`, `POST /api/recrawl-policies`, `DELETE /api/recrawl-policies`.
   - Admin UI (`ui/src/pages/admin.astro`): A **Recrawl Policies** section to create, toggle, or delete recurring schedules.

## Consequences

- Index freshness is maintained automatically without manual intervention.
- Unchanged Pages incur only a lightweight conditional HEAD/GET `304` check.
