BINARY := bin/ciel

.PHONY: build run test test-py lint-py test-all tidy clean

build:
	@mkdir -p bin
	@go build -o $(BINARY) ./cmd/ciel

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
