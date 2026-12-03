# Site Search Engine

A search engine system that crawls configured websites, indexes their content, and provides a search interface shipped as a single binary.

## Language

**Target Site**:
A configured website domain and entry URL designated for discovery, crawling, and indexing.
_Avoid_: Source, feed, seed URL

**Page**:
A single crawled web resource identified by its canonical URL, containing extracted text, title, and metadata.
_Avoid_: Document, webpage, file, item

**Image Metadata**:
Extracted descriptive attributes of an embedded graphic or photo, including image URL, alt text, title attribute, surrounding caption, and source page context.
_Avoid_: Picture info, photo data, asset tag

**Crawler**:
The component that orchestrates URL discovery, queue scheduling, and boundary enforcement for Target Sites.
_Avoid_: Spider, scraper, harvester

**Crawl Job**:
An active or scheduled crawling task associated with a Target Site, tracking visited pages, pending queue, and execution status.
_Avoid_: Crawl process, scrape session, task

**Fetcher**:
The component responsible for retrieving raw HTML of a URL, either via direct HTTP or via a headless browser engine.
_Avoid_: Downloader, client, reader

**Static Fetcher**:
A lightweight HTTP client that retrieves raw HTML documents directly over standard HTTP/HTTPS.
_Avoid_: Simple fetcher, curl client

**Dynamic Fetcher**:
A headless browser automation client (via Chrome DevTools Protocol) that executes client-side JavaScript to render SPA pages before content extraction.
_Avoid_: Headless scraper, browser crawler

**Extractor**:
The pipeline component that parses raw HTML, strips boilerplate (scripts, navigation, footer, ads), and extracts the primary content, title, metadata, and image entities.
_Avoid_: Parser, cleaner, sanitizer

**Index**:
The persistence-backed full-text searchable store mapping terms to indexed Pages and Images with scoring metadata.
_Avoid_: Catalog, database, archive

**Posting**:
A record in the index linking an indexed term to a specific Page or Image along with term frequency and position data.
_Avoid_: Entry, record, occurrence

**Snippet**:
A brief contextual excerpt of a Page's body surrounding matched search terms, with highlighted keywords.
_Avoid_: Summary, preview, excerpt

**Site Graph**:
The directed network visualization and data structure representing hyperlink relationships between discovered domains.
_Avoid_: Link tree, web chart, network map

**Domain Node**:
A unique hostname or target origin vertex within the Site Graph.
_Avoid_: Site bubble, host circle, point

**Link Edge**:
A directed hyperlink connection between a source domain and target domain with reference frequency weight.
_Avoid_: Line, connection pointer, link arrow

**Discovered Domain**:
An external domain identified from outbound links during target site crawling, recorded for review, connectivity tracking, or autonomous child crawl queueing.
_Avoid_: Found site, external link target, foreign url

**Universal Blocklist**:
A persistent, system-wide registry of barred domains and wildcard subdomains that strictly prohibits the Crawler from queueing, fetching, or retaining matching content across all Crawl Jobs.
_Avoid_: Blacklist, ban list, ignore list, exclusion list

**Universal Allowlist**:
A persistent, system-wide registry of approved domains and subdomains that strictly limits the Crawler to permitted targets when operating under Allowlist Mode.
_Avoid_: Whitelist, safe list, pass list, permit catalog

**Filter Mode**:
The global boundary evaluation strategy of the Crawler, operating either as Blocklist Mode (open discovery, deny-by-exception) or Allowlist Mode (strict walled-garden, allow-by-exception).
_Avoid_: Crawl mode, security state, filter state

**PageRank**:
A link-analysis algorithm that assigns an authority score to each Page or Domain Node based on directed inbound Link Edges, used to boost relevance rankings in search results.
_Avoid_: Link weight, popularity index, domain authority score

**Result Card**:
A visual presentation of an indexed Page on the search results page, displaying its title, URL breadcrumb, favicon, contextual snippet, and optional thumbnail or publication metadata.
_Avoid_: Search hit, document box, search row

**Faceted Filter**:
A search query constraint enabling dynamic narrowing of search results by indexed attributes such as target domain, crawled time window, or media content type.
_Avoid_: Search facet, tag limiter, side filter

**Path Rule**:
A pattern constraint (prefix, glob, or regex) applied to a Crawl Job to restrict page extraction to matching URL paths or skip excluded path segments.
_Avoid_: Crawl mask, url filter, path whitelist

**Sitemap Ingestion**:
The automated discovery, downloading, and XML parsing of a Target Site's `sitemap.xml` or `sitemap_index.xml` to populate the Crawl Job queue directly.
_Avoid_: Sitemap feed, xml scraper, url bulk import

**Service Manager**:
The system facility and CLI coordinator responsible for registering, configuring, starting, and monitoring GoSearch as a managed background OS daemon (Windows Service, systemd, or launchd).
_Avoid_: Daemonizer, task runner, process wrapper

**Self-Update**:
The automated mechanism that checks release feeds, downloads matching binary artifacts, verifies authenticity checksums, and atomically replaces the running executable with automatic rollback on failure.
_Avoid_: Auto-patcher, binary refresher, hot reload

**Data Purge**:
The explicit, confirmed deletion of persistent search indices, bbolt state databases, and metadata directories during uninstallation.
_Avoid_: Clear storage, wipe db, reset state

**Cached Snapshot**:
A compressed, sanitized HTML representation of a crawled Page retained in persistent storage, served in a read-only viewer when the live Target Site is unreachable or when historical inspection is requested.
_Avoid_: Page cache, stored copy, html dump, snapshot archive

**Preview Modal**:
An interactive dialog on the search interface that overlays a responsive, sandboxed rendering or metadata inspection of a selected Result Card without navigating away from active search results.
_Avoid_: Quick look popup, page previewer, detail view

**Query Suggestion**:
An indexed prefix-matched search term, past query, or Page title offered dynamically as the user types in the search bar.
_Avoid_: Autocomplete item, search hint, prompt

**Recrawl Policy**:
A recurring schedule and conditional-fetch configuration attached to a Target Site that triggers periodic Crawl Jobs to refresh changed Pages.
_Avoid_: Cron job, auto-spider, refresh timer

**Content Fingerprint**:
A cryptographic hash (SHA-256) of a Page's extracted text used to detect unchanged content during recrawls and skip redundant Index writes.
_Avoid_: Page hash, text checksum, body digest
