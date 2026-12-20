BINARY := bin/ciel

.PHONY: build release run test test-py lint-py test-all tidy clean

build:
	@mkdir -p bin
	@go build -o $(BINARY) ./cmd/ciel

release:
	@mkdir -p bin
	GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o bin/ciel-linux-amd64 ./cmd/ciel
	GOOS=linux GOARCH=arm64 go build -trimpath -ldflags "-s -w" -o bin/ciel-linux-arm64 ./cmd/ciel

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
