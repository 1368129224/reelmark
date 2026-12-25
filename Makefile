GO ?= go
BIN ?= bin/reelmark

.PHONY: build test test-race vet lint e2e docker docker-slim clean

build:
	CGO_ENABLED=0 $(GO) build -trimpath -ldflags="-s -w" -o $(BIN) ./cmd/reelmark

test:
	$(GO) test ./...

test-race:
	$(GO) test -race ./...

vet:
	$(GO) vet ./...

e2e: build
	PLAYWRIGHT_PATH="$(PLAYWRIGHT_PATH)" REELMARK_BIN="$(abspath $(BIN))" node scripts/e2e.cjs

docker:
	docker build -t reelmark:latest .

docker-slim:
	docker build --build-arg INSTALL_FFMPEG=false -t reelmark:slim .

clean:
	rm -rf bin
