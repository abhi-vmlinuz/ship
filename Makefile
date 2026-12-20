SHELL := /bin/sh

APP  := ship
BIN  := bin/$(APP)

PREFIX      ?= $(HOME)/.local
BINDIR      ?= $(PREFIX)/bin
MANDIR      ?= $(PREFIX)/share/man/man1
BASHCOMPDIR ?= $(PREFIX)/share/bash-completion/completions
ZSHCOMPDIR  ?= $(PREFIX)/share/zsh/site-functions
FISHCOMPDIR ?= $(PREFIX)/share/fish/vendor_completions.d

GO    := go
GOFMT := gofmt

.PHONY: help all build test lint format check install uninstall clean

help: ## Show the available targets
	@awk 'BEGIN {FS = ":.*##"; printf "Usage:\n  make <target>\n\nTargets:\n"} /^[a-zA-Z0-9_-]+:.*?##/ {printf "  %-10s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

all: check build

build: ## Build the ship binary into bin/
	@mkdir -p $(dir $(BIN))
	$(GO) build -trimpath -o $(BIN) .

test: ## Run the test suite
	$(GO) test ./...

lint: ## Vet the code and fail on unformatted files
	$(GO) vet ./...
	@files="$$($(GOFMT) -l .)"; \
	if [ -n "$$files" ]; then echo "gofmt needed on:"; echo "$$files"; exit 1; fi

format: ## Format the Go sources
	$(GOFMT) -w .

check: lint test ## Run lint and tests

install: build ## Install binary, man page and completions (PREFIX defaults to ~/.local)
	install -d $(BINDIR) $(MANDIR) $(BASHCOMPDIR) $(ZSHCOMPDIR) $(FISHCOMPDIR)
	install -m 755 $(BIN) $(BINDIR)/$(APP)
	install -m 644 man/ship.1 $(MANDIR)/ship.1
	install -m 644 completions/ship.bash $(BASHCOMPDIR)/$(APP)
	install -m 644 completions/ship.zsh $(ZSHCOMPDIR)/_$(APP)
	install -m 644 completions/ship.fish $(FISHCOMPDIR)/$(APP).fish

uninstall: ## Remove exactly what install placed
	rm -f $(BINDIR)/$(APP) $(MANDIR)/ship.1 $(BASHCOMPDIR)/$(APP) $(ZSHCOMPDIR)/_$(APP) $(FISHCOMPDIR)/$(APP).fish

clean: ## Remove build artifacts
	rm -rf bin