BINARY := bin/ciel

.PHONY: build run test tidy clean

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
