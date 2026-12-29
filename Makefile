SHELL := bash
.DEFAULT_GOAL := check
.PHONY: setup web format format-check lint complexity-baseline clones-baseline typecheck arch test-unit test-integration race audit bench build dist install check verify-up

# Every tool version comes from mise.toml (`mise install`).
VERSION := $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)
PREFIX ?= $(HOME)/.local

setup:
	pnpm install --frozen-lockfile
	go mod download
	go mod download -modfile=go.tool.mod

# Bundles the viewer, the player and the in-board runtime into the Go binary's assets.
web:
	node scripts/build-web.mjs

format:
	pnpm exec prettier --write --log-level warn .
	golangci-lint fmt ./...

format-check:
	pnpm exec prettier --check --log-level warn .
	golangci-lint fmt --diff ./...

lint: web
	node scripts/check-pins.mjs
	node scripts/check-suppressions.mjs
	node scripts/check-complexity.mjs
	node scripts/check-clones.mjs
	node scripts/check-dead-code.mjs
	pnpm exec knip --production
	pnpm exec eslint --max-warnings 0 .
	golangci-lint run ./...

# Record improvements in the baselines. They only lower or drop entries.
complexity-baseline:
	node scripts/check-complexity.mjs --update
clones-baseline:
	node scripts/check-clones.mjs --update

typecheck: web
	pnpm exec tsc -p web
	go vet ./...
	go vet -tags integration ./...

arch: web
	golangci-lint run --enable-only depguard ./...

test-unit: web
	node --test scripts/*.test.mjs 'web/src/**/*.test.ts'
	go test ./...

# Real files, real HTTP and real Chromium (needs `chromium` on the PATH, or OAC_CHROMIUM).
test-integration: web
	go test -tags integration -count=1 ./tests/integration/...

# Looks for data races, with the real server and browser too. It needs a C compiler. The tests left
# out measure time, which the detector stretches; test-integration runs them.
race: web
	CGO_ENABLED=1 go test -race ./...
	CGO_ENABLED=1 go test -race -tags integration -count=1 -skip 'staysQuick|AfterAnOverflow' ./tests/integration/...

# Fails when something we use has a known vulnerability that reaches us.
audit: web
	pnpm audit
	go run golang.org/x/vuln/cmd/govulncheck@v1.11.0 ./...

# Fails when an operation is slower than its budget (docs/performance.md).
bench: web
	go test -tags performance -count=1 -v ./tests/performance/...

build: web
	CGO_ENABLED=0 go build -trimpath -ldflags="$(LDFLAGS)" -o bin/oac ./cmd/oac

# One archive per platform, with the licences that must travel with the binary.
PLATFORMS := linux_amd64 linux_arm64 darwin_amd64 darwin_arm64
dist: $(PLATFORMS:%=dist-%)
	cd dist && sha256sum oac_$(VERSION)_*.tar.gz > SHA256SUMS

dist-%: web
	GOOS=$(word 1,$(subst _, ,$*)) GOARCH=$(word 2,$(subst _, ,$*)) CGO_ENABLED=0 \
		go build -trimpath -ldflags="$(LDFLAGS)" -o dist/$*/oac ./cmd/oac
	tar -czf dist/oac_$(VERSION)_$*.tar.gz LICENSE.md THIRD_PARTY_NOTICES.md README.md -C dist/$* oac

install: build
	mkdir -p $(PREFIX)/bin && install -m 755 bin/oac $(PREFIX)/bin/oac

check: format-check lint typecheck arch test-unit build

# Serves a scratch copy of an example in the foreground: make verify-up EXAMPLE=bakery
EXAMPLE ?= bakery
verify-up: build
	./scripts/verify-up.sh $(EXAMPLE)
