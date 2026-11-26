.PHONY: all build build-ui build-server clean test run

BINARY_NAME=auraseek
VERSION?=$(shell git describe --tags --always --dirty 2>/dev/null || echo "v1.0.0-dev")
COMMIT?=$(shell git rev-parse --short HEAD 2>/dev/null || echo "none")
BUILD_DATE?=$(shell date +%Y-%m-%d)
LDFLAGS=-s -w -X auraseek/internal/cli.Version=$(VERSION) -X auraseek/internal/cli.Commit=$(COMMIT) -X auraseek/internal/cli.BuildDate=$(BUILD_DATE)

all: build

build-ui:
	@echo "==> Building Astro MPA UI with pnpm..."
	cd ui && pnpm install && pnpm run build

build-server:
	@echo "==> Compiling Go binary with embedded UI (version: $(VERSION))..."
	mkdir -p bin
	go build -ldflags="$(LDFLAGS)" -o bin/$(BINARY_NAME) ./cmd/server

build: build-ui build-server
	@echo "==> Build complete: bin/$(BINARY_NAME)"

run: build
	./bin/$(BINARY_NAME)

clean:
	rm -rf bin/ ui/dist/ data/
