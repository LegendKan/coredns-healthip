.PHONY: all build test clean docker

PLUGIN_NAME := coredns-healthip
COREDNS_VERSION := v1.11.3

all: build

# Build CoreDNS with the plugin
build:
	@echo "Building CoreDNS with $(PLUGIN_NAME) plugin..."
	@if [ ! -d "coredns" ]; then \
		git clone --depth 1 --branch $(COREDNS_VERSION) https://github.com/coredns/coredns.git; \
	fi
	@cd coredns && \
		sed -i '/^file:file$$/a healthip:github.com/yourname/coredns-healthip' plugin.cfg && \
		go mod edit -replace github.com/yourname/coredns-healthip=../ && \
		go generate && \
		go build -o ../coredns-$(PLUGIN_NAME)
	@echo "Build complete: coredns-$(PLUGIN_NAME)"

# Run tests
test:
	go test -v -race ./...

# Run tests with coverage
coverage:
	go test -v -race -coverprofile=coverage.out ./...
	go tool cover -html=coverage.out -o coverage.html

# Clean build artifacts
clean:
	rm -rf coredns coredns-$(PLUGIN_NAME) coverage.out coverage.html

# Build Docker image
docker:
	docker build -t $(PLUGIN_NAME):latest .

# Run linter
lint:
	golangci-lint run ./...

# Format code
fmt:
	go fmt ./...

# Update dependencies
deps:
	go mod tidy
	go mod download

# Show help
help:
	@echo "Available targets:"
	@echo "  build     - Build CoreDNS with the plugin"
	@echo "  test      - Run tests"
	@echo "  coverage  - Run tests with coverage report"
	@echo "  clean     - Clean build artifacts"
	@echo "  docker    - Build Docker image"
	@echo "  lint      - Run linter"
	@echo "  fmt       - Format code"
	@echo "  deps      - Update dependencies"
