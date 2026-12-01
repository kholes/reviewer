.PHONY: build test fmt tidy run

BIN := bin/reviewer

build:
	go build -o $(BIN) ./cmd/reviewer

test:
	go test ./...

fmt:
	gofmt -w ./cmd ./internal

tidy:
	go mod tidy

run: build
	./$(BIN) review --help
