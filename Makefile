.PHONY: all build build-ui build-server clean test run

BINARY_NAME=search-engine

all: build

build-ui:
	@echo "==> Building Astro MPA UI with pnpm..."
	cd ui && pnpm install && pnpm run build

build-server:
	@echo "==> Compiling Go binary with embedded UI..."
	mkdir -p bin
	go build -ldflags="-s -w" -o bin/$(BINARY_NAME) ./cmd/server

build: build-ui build-server
	@echo "==> Build complete: bin/$(BINARY_NAME)"

run: build
	./bin/$(BINARY_NAME)

clean:
	rm -rf bin/ ui/dist/ data/
