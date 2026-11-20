# 0010. Site Connectivity Graph and Outbound Link Storage

Date: 2026-11-20

## Status

Accepted

## Context

The engine requires a high-performance visual graph in the Crawler Admin dashboard showing how crawled websites interconnect. Previously, `extractor.Extract` discarded all hyperlinks whose host did not match the current crawl target domain. To render an accurate network of connected sites, cross-domain link relationships must be captured during content extraction and persisted with low overhead.

## Decision

1. **Extractor Update**: Modify `extractor.Extract` to separate links into internal (same-host for crawl queue discovery) and external (cross-domain for connectivity analysis).
2. **Persistence Model**: Store directed domain edges in a dedicated bbolt bucket (`site_edges`) keyed by `source_domain\x00target_domain`, maintaining an incrementing connection frequency weight.
3. **Graph API**: Provide `GET /api/graph` returning `{ nodes: [...], edges: [...] }` with degrees and connection weights.
4. **Interactive Canvas Renderer**: Implement an HTML5 2D Canvas force-directed physics simulation supporting 60 FPS rendering, pan/zoom, node dragging, and connection inspection without DOM rendering bottlenecks.

## Consequences

- Outbound domain connections are collected during standard crawl jobs without slowing down indexing.
- The graph supports smooth rendering of hundreds of interconnected domains at high framerates.
- Cross-domain links do not leak into the restricted internal crawl queue, preserving crawl depth boundaries.
