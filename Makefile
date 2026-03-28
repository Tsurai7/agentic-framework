.PHONY: build install tidy lint clean release

BIN     := agentic
VERSION := $(shell git describe --tags --always --dirty 2>/dev/null || echo "dev")
LDFLAGS := -s -w -X main.version=$(VERSION)

build:
	go build -trimpath -ldflags="$(LDFLAGS)" -o $(BIN) ./cmd

install: build
	install -m 0755 $(BIN) /usr/local/bin/$(BIN)

tidy:
	go mod tidy

lint:
	golangci-lint run ./...

clean:
	rm -f $(BIN)

release:
	@echo "Building release binaries for all platforms..."
	@mkdir -p dist
	GOOS=linux   GOARCH=amd64  CGO_ENABLED=0 go build -trimpath -ldflags="$(LDFLAGS)" -o dist/$(BIN)-linux-amd64   ./cmd
	GOOS=linux   GOARCH=arm64  CGO_ENABLED=0 go build -trimpath -ldflags="$(LDFLAGS)" -o dist/$(BIN)-linux-arm64   ./cmd
	GOOS=darwin  GOARCH=amd64  CGO_ENABLED=0 go build -trimpath -ldflags="$(LDFLAGS)" -o dist/$(BIN)-darwin-amd64  ./cmd
	GOOS=darwin  GOARCH=arm64  CGO_ENABLED=0 go build -trimpath -ldflags="$(LDFLAGS)" -o dist/$(BIN)-darwin-arm64  ./cmd
	GOOS=windows GOARCH=amd64  CGO_ENABLED=0 go build -trimpath -ldflags="$(LDFLAGS)" -o dist/$(BIN)-windows-amd64.exe ./cmd
	@echo "Binaries written to dist/"
