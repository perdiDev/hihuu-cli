BINARY     := hihuu
PKG        := ./cmd/hihuu
DIST_DIR   := dist
VERSION    ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT     ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo none)
BUILD_DATE ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
DEFAULT_API_URL ?= https://hihuu-backend.devnamous.workers.dev
LDFLAGS    := -s -w -X main.version=$(VERSION) -X main.commit=$(COMMIT) -X main.buildDate=$(BUILD_DATE) -X github.com/perdidev/hihuu-cli/internal/config.DefaultAPIURL=$(DEFAULT_API_URL)

PLATFORMS  := linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64

.PHONY: help build install test test-race cover vet fmt fmt-check check release clean

help: ## Show available make targets
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  %-14s %s\n", $$1, $$2}'

build: ## Build the hihuu binary for the current OS/arch
	go build -trimpath -ldflags "$(LDFLAGS)" -o $(BINARY) $(PKG)

install: ## Install hihuu into GOBIN / GOPATH/bin
	go install -trimpath -ldflags "$(LDFLAGS)" $(PKG)

test: ## Run unit tests
	go test ./...

test-race: ## Run unit tests with the race detector
	go test -race ./...

cover: ## Run unit tests with coverage report
	go test -race -coverprofile=coverage.out ./...
	go tool cover -func=coverage.out

vet: ## Run go vet
	go vet ./...

fmt: ## Format Go source files
	gofmt -s -w .

fmt-check: ## Verify Go source files are properly formatted
	@unformatted=$$(gofmt -s -l .); \
	if [ -n "$$unformatted" ]; then \
		echo "Unformatted files:"; \
		echo "$$unformatted"; \
		exit 1; \
	fi

check: fmt-check vet test-race ## Run all quality checks (fmt, vet, test-race)

release: ## Cross-compile release archives and SHA-256 checksums into dist/
	@rm -rf $(DIST_DIR)
	@mkdir -p $(DIST_DIR)
	@for platform in $(PLATFORMS); do \
		os=$${platform%/*}; \
		arch=$${platform#*/}; \
		ext=""; \
		if [ "$$os" = "windows" ]; then ext=".exe"; fi; \
		out="$(DIST_DIR)/$(BINARY)_$(VERSION)_$${os}_$${arch}"; \
		echo "Building $${os}/$${arch}..."; \
		mkdir -p "$$out"; \
		CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch go build -trimpath -ldflags "$(LDFLAGS)" -o "$$out/$(BINARY)$$ext" $(PKG); \
		cp README.md "$$out/"; \
		if [ "$$os" = "windows" ]; then \
			(cd "$(DIST_DIR)" && zip -q -r "$(BINARY)_$(VERSION)_$${os}_$${arch}.zip" "$(BINARY)_$(VERSION)_$${os}_$${arch}"); \
		else \
			tar -C "$(DIST_DIR)" -czf "$(DIST_DIR)/$(BINARY)_$(VERSION)_$${os}_$${arch}.tar.gz" "$(BINARY)_$(VERSION)_$${os}_$${arch}"; \
		fi; \
		rm -rf "$$out"; \
	done
	@(cd "$(DIST_DIR)" && sha256sum *.tar.gz *.zip > checksums.txt)
	@echo "Release artifacts written to $(DIST_DIR)/"

clean: ## Remove build and coverage artifacts
	rm -rf $(BINARY) $(BINARY).exe $(DIST_DIR) coverage.out
