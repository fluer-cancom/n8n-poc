BINARY_NAME=terraform-pdf-docs
VERSION?=0.1.0
BUILD_TIME=$(shell date -u '+%Y-%m-%dT%H:%M:%SZ')
LDFLAGS=-ldflags "-s -w -X main.version=$(VERSION) -X main.buildTime=$(BUILD_TIME)"

.PHONY: build clean install test tidy

## build: Build the binary
build: tidy
	go build $(LDFLAGS) -o $(BINARY_NAME) .

## install: Install to /usr/local/bin
install: build
	sudo cp $(BINARY_NAME) /usr/local/bin/$(BINARY_NAME)

## clean: Remove build artifacts
clean:
	rm -f $(BINARY_NAME)
	rm -f $(BINARY_NAME)-*

## tidy: Download dependencies
tidy:
	go mod tidy

## test: Run tests
test:
	go test ./...

## build-all: Cross compile for Linux, macOS, Windows
build-all: tidy
	GOOS=darwin  GOARCH=arm64 go build $(LDFLAGS) -o $(BINARY_NAME)-darwin-arm64 .
	GOOS=darwin  GOARCH=amd64 go build $(LDFLAGS) -o $(BINARY_NAME)-darwin-amd64 .
	GOOS=linux   GOARCH=amd64 go build $(LDFLAGS) -o $(BINARY_NAME)-linux-amd64 .
	GOOS=windows GOARCH=amd64 go build $(LDFLAGS) -o $(BINARY_NAME)-windows-amd64.exe .
