.PHONY: help build lint test check

help:
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  %-14s %s\n", $$1, $$2}'

build: ## Build vmlab binary
	go build -o bin/vmlab ./cmd/vmlab

lint: ## Run gofmt check and go vet
	@unformatted=$$(gofmt -l .); if [ -n "$$unformatted" ]; then echo "Unformatted Go files:"; echo "$$unformatted"; exit 1; fi
	go vet ./...

test: ## Run test suite
	go test -race ./...

check: lint test ## Run all verification checks
