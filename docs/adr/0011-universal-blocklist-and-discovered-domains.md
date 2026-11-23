# 0011. Universal Blocklist and Discovered Domains Management

Date: 2026-11-23

## Status

Accepted

## Context

As the crawler ingests target websites, it discovers thousands of external hostnames via outbound hyperlinks. Operators require a dedicated interface to search, sort, inspect, and bulk-queue these discovered domains for autonomous crawling. Furthermore, operators need a system-wide boundary mechanism ("Universal Blocklist") to permanently bar spam, advertising, adult, or malicious domains from ever being queued, crawled, or served in search results.

## Decision

1. **Dedicated View**: Implement a top-level `/domains/` page accessible from the global navigation bar, featuring multi-column sorting (inbound links, domain name, first seen, last seen), status filtering (all, uncrawled, queued, crawled, blocked), and batch/bulk operations.
2. **Universal Blocklist Storage & Boundary Enforcement**: Store blocked domains in a persistent BoltDB bucket (`universal_blocklist`) with fast in-memory prefix/subdomain matching. Any URL whose host matches a blocked rule or any of its subdomains (e.g., blocking `example.com` blocks `*.example.com`) is immediately dropped at the crawl queue boundary across all current and future jobs.
3. **Purge on Block**: Adding a domain to the Universal Blocklist immediately aborts any active crawl jobs targeting that domain, flushes any pending queue items, and purges previously indexed pages for that domain from the search index and storage.
4. **Restoration Semantics**: Removing a domain from the blocklist resets its discovery status to `uncrawled`, allowing future crawls only when explicitly requested.

## Consequences

- Unwanted domains can be barred globally in 1 click, saving bandwidth and keeping search results clean.
- Existing indexed junk from newly blocked sites is automatically evicted from search results.
- Bulk actions eliminate tedious repetitive operations when triaging large discovery catalogs.
