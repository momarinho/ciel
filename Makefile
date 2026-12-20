BINARY := bin/ciel
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
BUILD_DATE ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
VERSION_LDFLAGS := -X github.com/momarinho/ciel/internal/version.Version=$(VERSION) -X github.com/momarinho/ciel/internal/version.Commit=$(COMMIT) -X github.com/momarinho/ciel/internal/version.BuildDate=$(BUILD_DATE)

.PHONY: build release run test test-py lint-py test-all tidy clean

build:
	@mkdir -p bin
	@go build -ldflags "$(VERSION_LDFLAGS)" -o $(BINARY) ./cmd/ciel

release:
	@mkdir -p bin
	GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "-s -w $(VERSION_LDFLAGS)" -o bin/ciel-linux-amd64 ./cmd/ciel
	GOOS=linux GOARCH=arm64 go build -trimpath -ldflags "-s -w $(VERSION_LDFLAGS)" -o bin/ciel-linux-arm64 ./cmd/ciel

run: build
	./$(BINARY)

test:
	go test -v -race ./...

tidy:
	go mod tidy

clean:
	rm -rf bin

test-py:
	cd sidecar && uv run pytest -v

lint-py:
	cd sidecar && uv run ruff check .

test-all: test test-py lint-py
