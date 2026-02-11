.PHONY: build clean test-unit test-e2e test-all

# Binary name
BINARY_NAME=kurtosis-chaos

# Build directory
BUILD_DIR=./build

# Build the binary
build:
	@mkdir -p $(BUILD_DIR)
	go build -o $(BUILD_DIR)/$(BINARY_NAME) ./cmd/kurtosis-chaos

# Clean build artifacts
clean:
	@rm -rf $(BUILD_DIR)

# Unit tests only (fast, no infrastructure required)
test-unit:
	go test -v -count=1 -timeout=5m ./...

# E2E tests (require K8s + Chaos Mesh + Kurtosis)
test-e2e:
	go test -v -count=1 -tags=e2e -timeout=30m ./...

lint:
	golangci-lint run --config .golangci.yml ./...
# Run all tests (unit + e2e)
test-all: test-unit test-e2e

.DEFAULT_GOAL := build
