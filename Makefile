BINARY  := reposcope
PKG     := github.com/iAbasekeme/RepoScope
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X $(PKG)/internal/cli.Version=$(VERSION)

.PHONY: build install test cover lint fmt smoke clean

build:
	go build -ldflags "$(LDFLAGS)" -o bin/$(BINARY) ./cmd/reposcope

install:
	go install -ldflags "$(LDFLAGS)" ./cmd/reposcope

test:
	go test -race ./...

cover:
	go test -coverprofile=coverage.out ./... && go tool cover -func=coverage.out

lint:
	go vet ./...
	@test -z "$$(gofmt -l .)" || (echo "gofmt needed:"; gofmt -l .; exit 1)

fmt:
	gofmt -w .

# Hits the real GitHub API (uses quota).
smoke: build
	./bin/$(BINARY) repo golang/go
	./bin/$(BINARY) issues spf13/cobra --limit 5
	./bin/$(BINARY) compare gin-gonic/gin labstack/echo
	./bin/$(BINARY) rate-limit

clean:
	rm -rf bin coverage.out
