BINARY_NAME=devtrack
BIN_DIR=$(shell pwd)/bin
GORELEASER=$(BIN_DIR)/goreleaser
GOIMPORTS=$(BIN_DIR)/goimports
LINTER=$(BIN_DIR)/golangci-lint
MOCKERY=$(BIN_DIR)/mockery
GOLANGCI_LINT_VERSION=v2.15.0

VERSION?=$(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS=-s -w -X main.version=$(VERSION)

.PHONY: all tools mocks fmt lint test test-coverage check build dist clean

all: fmt lint test build

tools:
	@echo "Installing tools to $(BIN_DIR)..."
	@mkdir -p $(BIN_DIR)
	GOBIN=$(BIN_DIR) go install github.com/goreleaser/goreleaser/v2@latest
	GOBIN=$(BIN_DIR) go install golang.org/x/tools/cmd/goimports@latest
	GOBIN=$(BIN_DIR) go install github.com/vektra/mockery/v3@latest
	GOBIN=$(BIN_DIR) go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)

mocks:
	@echo "Generating mocks..."
	$(MOCKERY)

fmt:
	@echo "Formatting code..."
	$(GOIMPORTS) -w .
	gofmt -s -w .

lint:
	@echo "Running linter..."
	$(LINTER) run ./...

test:
	@echo "Running tests..."
	go test -race ./...

test-coverage:
	@echo "Running tests with coverage..."
	go test -coverprofile=coverage.txt -covermode=atomic ./...
	@grep -vE 'devtrack/(test/|cmd/|main\.go)' coverage.txt > coverage.tmp && mv coverage.tmp coverage.txt
	go tool cover -func=coverage.txt

check:
	@echo "Checking GoReleaser configuration..."
	$(GORELEASER) check

build:
	@echo "Building for current OS..."
	@mkdir -p $(BIN_DIR)
	go build -trimpath -ldflags="$(LDFLAGS)" -o $(BIN_DIR)/$(BINARY_NAME) .

dist:
	@echo "Building for all platforms using GoReleaser (snapshot mode)..."
	$(GORELEASER) release --snapshot --clean

clean:
	@echo "Cleaning binaries and dist..."
	@rm -f $(BIN_DIR)/$(BINARY_NAME)
	@rm -rf dist/
	@rm -f coverage.txt coverage.tmp
