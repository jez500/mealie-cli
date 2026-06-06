.PHONY: build test lint install clean

build:
	go build -o bin/mealie ./cmd/mealie

test:
	go test ./...

lint:
	golangci-lint run

install:
	go install ./cmd/mealie

clean:
	rm -rf bin/

build-mcp:
	go build -o bin/mealie-mcp ./cmd/mealie-mcp

install-mcp:
	go install ./cmd/mealie-mcp

build-all: build build-mcp
