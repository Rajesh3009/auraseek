#!/usr/bin/env bash
# Runs 3 concurrent GoSearch instances with distinct UI design themes on separate ports.
set -e

DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" >/dev/null 2>&1 && pwd)"

echo "====================================================================="
echo "       GoSearch Multi-Theme Launcher (3 Design Worktrees)            "
echo "====================================================================="
echo ""

# Pre-seed data directories
for d in data_obsidian data_brutalist data_aurora; do
  if [ ! -d "$DIR/$d" ] && [ -d "$DIR/data" ]; then
    echo "Seeding $DIR/$d from ./data..."
    cp -r "$DIR/data" "$DIR/$d"
  fi
done

PIDS=()

cleanup() {
  echo ""
  echo "Stopping all server instances..."
  for pid in "${PIDS[@]}"; do
    kill "$pid" 2>/dev/null || true
  done
  echo "All instances stopped."
}
trap cleanup EXIT INT TERM

echo "Starting [Obsidian Precision] on http://localhost:8081"
"$DIR/worktrees/obsidian-precision/bin/search-engine" -port 8081 -data-dir "$DIR/data_obsidian" &
PIDS+=($!)

echo "Starting [Editorial Neo-Brutalist] on http://localhost:8082"
"$DIR/worktrees/editorial-brutalist/bin/search-engine" -port 8082 -data-dir "$DIR/data_brutalist" &
PIDS+=($!)

echo "Starting [Aurora Glassmorphism] on http://localhost:8083"
"$DIR/worktrees/aurora-glass/bin/search-engine" -port 8083 -data-dir "$DIR/data_aurora" &
PIDS+=($!)

echo ""
echo "All 3 UI designs are live:"
echo "  - Obsidian Precision:    http://localhost:8081"
echo "  - Editorial Brutalist:   http://localhost:8082"
echo "  - Aurora Glassmorphism:  http://localhost:8083"
echo ""
echo "Press Ctrl+C to stop all servers."

wait
