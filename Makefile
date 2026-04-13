.PHONY: help build build-release build-all test test-verbose test-cover clean install lint fmt vet run size

# Default target
.DEFAULT_GOAL := help

# Binary name
BINARY_NAME=snapman
BINARY_PATH=./$(BINARY_NAME)

# Installation path
INSTALL_PATH=/usr/local/bin

# Version info
VERSION?=$(shell git describe --tags --always --dirty 2>/dev/null || echo "dev")
COMMIT?=$(shell git rev-parse --short HEAD 2>/dev/null || echo "unknown")
BUILD_TIME?=$(shell date -u '+%Y-%m-%d_%H:%M:%S')

# Go parameters
GOCMD=go
GOBUILD=$(GOCMD) build
GOCLEAN=$(GOCMD) clean
GOTEST=$(GOCMD) test
GOGET=$(GOCMD) get
GOMOD=$(GOCMD) mod
GOFMT=$(GOCMD) fmt
GOVET=$(GOCMD) vet

# Build flags
LDFLAGS=-ldflags "\
	-s -w \
	-X main.version=$(VERSION) \
	-X main.commit=$(COMMIT) \
	-X main.buildTime=$(BUILD_TIME)"

# Build flags for release (optimized)
LDFLAGS_RELEASE=-ldflags "\
	-s -w \
	-X main.version=$(VERSION) \
	-X main.commit=$(COMMIT) \
	-X main.buildTime=$(BUILD_TIME)" \
	-trimpath

# Build flags for development (with debug info)
LDFLAGS_DEV=-ldflags "\
	-X main.version=$(VERSION) \
	-X main.commit=$(COMMIT) \
	-X main.buildTime=$(BUILD_TIME)"

help: ## Display this help message
	@echo "Available targets:"
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-15s\033[0m %s\n", $$1, $$2}'

build: ## Build the binary (development build)
	@echo "Building $(BINARY_NAME) (dev)..."
	@echo "Version: $(VERSION), Commit: $(COMMIT)"
	$(GOBUILD) $(LDFLAGS_DEV) -o $(BINARY_PATH) ./cmd/snapman
	@echo "✓ Build complete: $(BINARY_PATH)"
	@ls -lh $(BINARY_PATH)

build-release: ## Build optimized release binary
	@echo "Building $(BINARY_NAME) (release)..."
	@echo "Version: $(VERSION), Commit: $(COMMIT), Build time: $(BUILD_TIME)"
	$(GOBUILD) $(LDFLAGS_RELEASE) -o $(BINARY_PATH) ./cmd/snapman
	@echo "✓ Release build complete: $(BINARY_PATH)"
	@ls -lh $(BINARY_PATH)
	@echo "Binary info:"
	@file $(BINARY_PATH)
	@echo "Size comparison enabled: build with 'make build' to compare"

test: ## Run all tests
	@echo "Running tests..."
	$(GOTEST) ./pkg/...
	@echo "✓ Tests passed"

test-verbose: ## Run tests with verbose output
	@echo "Running tests (verbose)..."
	$(GOTEST) -v ./pkg/...

test-cover: ## Run tests with coverage report
	@echo "Running tests with coverage..."
	$(GOTEST) -cover ./pkg/...
	@echo ""
	@echo "Detailed coverage:"
	$(GOTEST) -coverprofile=coverage.out ./pkg/...
	$(GOCMD) tool cover -func=coverage.out
	@echo ""
	@echo "✓ Coverage report generated: coverage.out"
	@echo "  View HTML report: go tool cover -html=coverage.out"

test-html: ## Generate HTML coverage report
	@echo "Generating HTML coverage report..."
	$(GOTEST) -coverprofile=coverage.out ./pkg/...
	$(GOCMD) tool cover -html=coverage.out -o coverage.html
	@echo "✓ HTML coverage report: coverage.html"

clean: ## Remove build artifacts and test cache
	@echo "Cleaning..."
	$(GOCLEAN)
	rm -f $(BINARY_PATH)
	rm -f coverage.out coverage.html
	rm -rf dist/
	@echo "✓ Clean complete"

install: build-release ## Build and install to system (release build)
	@echo "Installing $(BINARY_NAME) to $(INSTALL_PATH)..."
	sudo mv $(BINARY_PATH) $(INSTALL_PATH)/
	@echo "✓ Installed to $(INSTALL_PATH)/$(BINARY_NAME)"

lint: ## Run golangci-lint (requires golangci-lint installed)
	@echo "Running linter..."
	@which golangci-lint > /dev/null || (echo "golangci-lint not found. Install: https://golangci-lint.run/usage/install/" && exit 1)
	golangci-lint run ./...
	@echo "✓ Lint complete"

fmt: ## Format code
	@echo "Formatting code..."
	$(GOFMT) ./...
	@echo "✓ Format complete"

vet: ## Run go vet
	@echo "Running go vet..."
	$(GOVET) ./...
	@echo "✓ Vet complete"

tidy: ## Tidy go.mod
	@echo "Tidying go.mod..."
	$(GOMOD) tidy
	@echo "✓ Tidy complete"

run: build ## Build and run with default config
	@echo "Running $(BINARY_NAME)..."
	$(BINARY_PATH)

deps: ## Download dependencies
	@echo "Downloading dependencies..."
	$(GOGET) -v ./...
	$(GOMOD) tidy
	@echo "✓ Dependencies downloaded"

all: clean fmt vet test build-release ## Run clean, fmt, vet, test, and build (release)
	@echo "✓ All tasks complete"

size: ## Compare binary sizes (dev vs release)
	@echo "Building both versions for size comparison..."
	@$(GOBUILD) $(LDFLAGS_DEV) -o snapman-dev ./cmd/snapman
	@$(GOBUILD) $(LDFLAGS_RELEASE) -o snapman-release ./cmd/snapman
	@echo ""
	@echo "Size comparison:"
	@ls -lh snapman-dev snapman-release | awk '{print $$9 ": " $$5}'
	@echo ""
	@echo "Stripping info:"
	@file snapman-dev | sed 's/snapman-dev:/DEV:    /'
	@file snapman-release | sed 's/snapman-release:/RELEASE:/'
	@rm -f snapman-dev snapman-release
	@echo ""
	@echo "✓ Use 'make build' for dev or 'make build-release' for production"

build-all: ## Build for multiple architectures (Linux only)
	@echo "Building for multiple architectures..."
	@mkdir -p dist
	GOOS=linux GOARCH=amd64 $(GOBUILD) $(LDFLAGS_RELEASE) -o dist/$(BINARY_NAME)-linux-amd64 ./cmd/snapman
	GOOS=linux GOARCH=arm64 $(GOBUILD) $(LDFLAGS_RELEASE) -o dist/$(BINARY_NAME)-linux-arm64 ./cmd/snapman
	@echo "✓ Binaries built:"
	@ls -lh dist/

.PHONY: test-integration
test-integration: ## Run integration tests (placeholder for future)
	@echo "No integration tests defined yet"
