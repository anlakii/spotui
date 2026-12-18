# spotui Makefile. Requires Go 1.24+. All builds are pure Go (CGO_ENABLED=0).

BINARY   := spotui
PKG      := ./cmd/spotui
DIST     := dist
VERSION  ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT   ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo none)
DATE     ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS  := -s -w -X main.version=$(VERSION) -X main.commit=$(COMMIT) -X main.date=$(DATE)
EXE      := $(if $(filter windows,$(shell go env GOOS)),.exe,)

export CGO_ENABLED := 0

# Release platforms (os/arch). linux/arm is built as ARMv7.
PLATFORMS := linux/amd64 linux/arm64 linux/arm darwin/arm64 darwin/amd64 windows/amd64 windows/arm64

.PHONY: all build run demo test race lint fmt cross clean help

all: lint test build

help: ## show targets
	@grep -E '^[a-z]+:.*## ' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  %-8s %s\n", $$1, $$2}'

build: ## build ./spotui
	go build -trimpath -ldflags "$(LDFLAGS)" -o $(BINARY)$(EXE) $(PKG)

run: build ## build and run (pass ARGS="...")
	./$(BINARY)$(EXE) $(ARGS)

demo: build ## run the offline demo
	./$(BINARY)$(EXE) --demo $(ARGS)

test: ## run tests
	go test ./...

race: ## run tests with the race detector (needs cgo)
	CGO_ENABLED=1 go test -race ./...

lint: ## go vet + gofmt check
	go vet ./...
	@out=$$(gofmt -l .); if [ -n "$$out" ]; then echo "gofmt needed:"; echo "$$out"; exit 1; fi

fmt: ## gofmt everything
	gofmt -w .

cross: ## build all release platforms into dist/
	@mkdir -p $(DIST)
	@for p in $(PLATFORMS); do \
		os=$${p%%/*}; arch=$${p#*/}; ext=; \
		if [ "$$os" = windows ]; then ext=.exe; fi; \
		out=$(DIST)/$(BINARY)_$${os}_$${arch}$$ext; \
		echo "  $$out"; \
		GOOS=$$os GOARCH=$$arch GOARM=7 go build -trimpath -ldflags "$(LDFLAGS)" -o $$out $(PKG) || exit 1; \
	done

clean: ## remove build output
	go clean
	rm -f $(BINARY) $(BINARY).exe
	rm -rf $(DIST)
