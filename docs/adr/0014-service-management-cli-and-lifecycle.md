# 0014. Service Management CLI, Self-Update, and Uninstallation

Date: 2026-11-26

## Status

Accepted

## Context

GoSearch is shipped as a self-contained single binary (`search-engine.exe` on Windows, `search-engine` on Linux/macOS). Currently, running GoSearch as a persistent background daemon requires manual shell backgrounding, scheduled scripts, or external service wrappers. There is also no automated mechanism to check for and apply binary updates or safely uninstall the engine and its background service registrations.

We need a unified CLI experience embedded directly in the single binary that allows:
1. Running in foreground (standard execution) or installing/managing an OS background service (Windows Service / Linux systemd / macOS launchd).
2. Atomic self-updating of the executable from release distribution channels without breaking active processes or data.
3. Safe uninstallation that de-registers the service, cleans up executables, and protects user crawl/index data unless explicit deletion is confirmed.

## Decision

1. **Embedded Subcommand Routing**: The primary binary `search-engine` will host CLI subcommands using standard Go flag sets:
   - Default / `search-engine run` (or flags without subcommand): Runs the search and crawler web server interactively in the foreground.
   - `search-engine service [install|uninstall|start|stop|restart|status]`: Interacts with the host OS service manager.
   - `search-engine update [--check|--apply|--channel <channel>]`: Performs version query, checksum verification, atomic binary replacement, and service restart.
   - `search-engine uninstall [--purge-data]`: Stops the background service, deregisters it, removes the binary, and preserves index/storage data unless `--purge-data` is specified.

2. **Cross-Platform OS Service Management**: We will use `github.com/kardianos/service` to support Windows Services, systemd (Linux), and launchd (macOS) via unified Go service interface calls.
   - Service Name: `GoSearch`
   - Display Name: `GoSearch Web Engine`
   - Description: `Self-contained BM25 Web Search & Crawler Service`
   - Startup Type: Automatic (starts on system boot)
   - Flag Persistence: Flags provided during `service install` (e.g. `-port`, `-data-dir`, `-no-dynamic`) are preserved in the registered service execution arguments.

3. **Atomic Self-Update**: On Windows, running binaries cannot be directly overwritten. The updater will download the matching target binary to a temporary file, verify its checksum/authenticity, rename the running binary to `.old`, move the new binary in place, and if running as an active service, request a service restart.
   - Release Channel: GitHub Releases API with SHA-256 checksum verification.
   - Subcommand Flags: `--check` (dry run), `--version <tag>` (pin/rollback), `--force` (bypass version equality check).

4. **Data Safety Guarantee**: Uninstallation defaults to leaving index (`./data/index`) and store (`./data/crawler.db`) intact to prevent accidental catastrophic data loss.
   - Interactive Safeguards: Terminal sessions prompt for confirmation (`[y/N]`) before binary removal and data purging.
   - Automation Support: `-y` / `--yes` flag allows non-interactive headless script execution. `--purge-data` is required to delete data files.

## Consequences

- Users can manage GoSearch on servers or local workstations without external tooling (like NSSM or hand-rolled systemd unit files).
- CLI commands remain backwards compatible with existing flag syntax (`-port`, `-data-dir`, `-no-dynamic`).
- Adds `github.com/kardianos/service` (a mature, zero-CGO package) as a dependency.
