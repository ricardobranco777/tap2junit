# SPDX-License-Identifier: BSD-2-Clause

GO       ?= go
FUZZTIME ?= 30s
VERSION   ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
PLATFORMS ?= linux/amd64 linux/arm64 linux/ppc64le linux/s390x
DISTDIR   ?= dist

PREFIX  ?= /usr/local
BINDIR  ?= $(PREFIX)/bin
INSTALL ?= install

.DEFAULT_GOAL := all

.PHONY: all build install uninstall fmt fmt-check vet lint tidy-check test test-strict update fuzz vulncheck check dist clean help

all: build ## Same as build

build: ## Build ./tap2junit
	$(GO) build -o tap2junit ./cmd/tap2junit

install: build ## Install into $(BINDIR) (honours PREFIX and DESTDIR)
	$(INSTALL) -d $(DESTDIR)$(BINDIR)
	$(INSTALL) -m 755 tap2junit $(DESTDIR)$(BINDIR)/tap2junit

uninstall: ## Remove the installed binary
	$(RM) $(DESTDIR)$(BINDIR)/tap2junit

fmt: ## Format the code
	gofmt -w .

fmt-check: ## Fail if any file needs formatting
	@test -z "$$(gofmt -l .)" || { gofmt -l .; echo "run 'make fmt'"; exit 1; }

vet: ## Run go vet
	$(GO) vet ./...

lint: ## Run golangci-lint
	golangci-lint run ./...

tidy-check: ## Fail if go.mod or go.sum need tidying
	$(GO) mod tidy -diff

test: ## Run the tests with the race detector
	$(GO) test -race ./...

test-strict: ## Like test, but fail instead of skip when xmllint is missing
	TAP2JUNIT_REQUIRE_XMLLINT=1 $(GO) test -race ./...

update: ## Rewrite the golden files (review the diff afterwards)
	$(GO) test -run TestGolden -update .

fuzz: ## Fuzz the parser and the converter (FUZZTIME=30s)
	$(GO) test ./tap -run '^$$' -fuzz FuzzParse -fuzztime $(FUZZTIME)
	$(GO) test . -run '^$$' -fuzz FuzzConvert -fuzztime $(FUZZTIME)

vulncheck: ## Run govulncheck
	$(GO) run golang.org/x/vuln/cmd/govulncheck@latest ./...

check: fmt-check vet lint tidy-check test-strict ## Everything CI runs, except fuzz and vulncheck

dist: ## Build static release binaries and SHA256SUMS into $(DISTDIR) (PLATFORMS, VERSION)
	$(RM) -r $(DISTDIR)
	mkdir -p $(DISTDIR)
	for p in $(PLATFORMS); do \
		os=$${p%/*}; arch=$${p#*/}; \
		echo "building $(DISTDIR)/tap2junit-$$os-$$arch"; \
		CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch $(GO) build -trimpath \
			-ldflags "-s -w -buildid= -X main.version=$(VERSION)" \
			-o $(DISTDIR)/tap2junit-$$os-$$arch ./cmd/tap2junit || exit 1; \
	done
	cd $(DISTDIR) && sha256sum tap2junit-* > SHA256SUMS

clean: ## Remove build output
	$(RM) -r tap2junit $(DISTDIR)

help: ## Show this help
	@grep -E '^[a-z-]+:.*## ' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "%-12s %s\n", $$1, $$2}'
