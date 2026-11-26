# Changelog

All notable changes to the AuraSeek project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [v1.0.0] - 2026-11-26

### Added
- Complete project rebrand to **AuraSeek** with Aurora Glassmorphism design system.
- Hybrid crawler combining high-throughput static HTTP parsing with headless dynamic rendering via `chromedp`.
- Bluge BM25 search engine with real-time indexing, rich snippet generation, and exact keyword highlighting.
- Embedded Astro 5 MPA frontend with responsive layout and theme toggle.
- Interactive Site Graph visualization exploring inter-domain and intra-domain topologies.
- Crawl management with configurable depth, concurrency, rate limiting, and sitemap ingestion.
- Universal domain allowlists, blocklists, and automated discovery queues.
- PageRank authority scoring and ranking integration.
- Standalone CLI subcommand suite with service management (`install`, `start`, `stop`, `restart`, `status`, `uninstall`).
- Atomic self-update system (`auraseek update`) with checksum verification and GitHub Releases integration.
- Multi-platform release automation via GitHub Actions with `-ldflags` version injection.
- Dynamic `GET /api/version` endpoint and footer version telemetry badge.
