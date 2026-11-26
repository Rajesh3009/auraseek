# 0015. Rebrand Project to AuraSeek

Date: 2026-11-26

## Status

Accepted

## Context

The search engine project was initially scaffolded under the generic name `GoSearch` with Go module path `search_engine_go` and binary output `search-engine`. Following the adoption of the Aurora Glassmorphism design and the addition of the background OS service management and self-update CLI, the project needs an official, distinctive, and modern brand name.

Web and GitHub searches confirmed that **AuraSeek** is completely unallocated as an open-source search engine or repository.

## Decision

1. **Brand Identity**: The project is renamed to **AuraSeek** (tagline: *Pure Go Full-Text Search Engine & Hybrid Web Crawler*).
2. **Go Module Path**: Rename module from `search_engine_go` to `auraseek` across `go.mod` and all Go internal package import statements.
3. **Binary Name**: The compiled executable will be `bin/auraseek.exe` (Windows) and `bin/auraseek` (Linux/macOS).
4. **Service Identity**: The registered OS service name is updated to `AuraSeek` with display name `AuraSeek Web Engine`.
5. **UI Header & Meta Titles**: The embedded Astro frontend brand logo, navigation header, and page titles will display **AuraSeek**.
6. **Documentation**: Update `README.md`, `GLOSSARY.md`, build scripts (`build.ps1`, `Makefile`), and ADR references to reflect `AuraSeek`.
7. **Data Safety**: Persistent storage in `./data` (Bluge index and bbolt database) is preserved with zero data loss.

## Consequences

- Clear, unique open-source identity without name clashes across GitHub or package registries.
- Consistent branding across the CLI, OS service manager, web frontend, and documentation.
