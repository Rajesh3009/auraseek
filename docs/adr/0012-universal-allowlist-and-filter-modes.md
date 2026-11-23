# 0012. Universal Allowlist and Global Filter Modes

Date: 2026-11-23

## Status

Accepted

## Context

While the Universal Blocklist (ADR 0011) operates as a deny-by-exception filter for open crawling, certain enterprise, intranet, and research search engines require a walled-garden architecture ("Allowlist Mode"). In this mode, the crawler must strictly refuse to crawl, queue, or discover any domain that has not been explicitly pre-approved in a Universal Allowlist.

## Decision

1. **Global Filter Mode**: Provide a persistent global switch (`blocklist` vs `allowlist`) stored in BoltDB.
2. **Universal Allowlist Storage**: Store permitted domains in a dedicated BoltDB bucket (`universal_allowlist`) with automatic subdomain inheritance (`foo.com` allows `*.foo.com`).
3. **Boundary Enforcement**:
   - In **Blocklist Mode** (default): Any domain is permitted unless present in the Universal Blocklist.
   - In **Allowlist Mode**: Only domains present in the Universal Allowlist are permitted; all others are rejected at the queue boundary and discovery phase.
   - Crawl requests submitted for non-allowlisted domains are rejected with a validation error.
4. **Immediate Transition Enforcement**: Switching to Allowlist Mode immediately aborts running jobs targeting un-allowlisted domains.
5. **UI Integration**: On `/domains/`, add an active Filter Mode toggle in the header, add a dedicated "Universal Allowlist" tab, and offer context-aware "Approve to Allowlist" actions on discovered domains.

## Consequences

- Search engines can operate either as an open-web discovery crawler or as a strictly controlled intranet/curated catalog.
- Domain rules are cleanly partitioned between prohibited targets (Blocklist) and approved targets (Allowlist).
