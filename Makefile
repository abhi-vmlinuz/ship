PREFIX ?= $(HOME)/.local
BINDIR ?= $(PREFIX)/bin
MANDIR ?= $(PREFIX)/share/man/man1
BASHCOMPDIR ?= $(PREFIX)/share/bash-completion/completions
ZSHCOMPDIR ?= $(PREFIX)/share/zsh/site-functions
FISHCOMPDIR ?= $(PREFIX)/share/fish/vendor_completions.d

.PHONY: all build test install uninstall

all: test build

build:
	go build -trimpath -o ship .

test:
	go test ./...

install: build
	install -d $(BINDIR) $(MANDIR) $(BASHCOMPDIR) $(ZSHCOMPDIR) $(FISHCOMPDIR)
	install -m 755 ship $(BINDIR)/ship
	install -m 644 man/ship.1 $(MANDIR)/ship.1
	install -m 644 completions/ship.bash $(BASHCOMPDIR)/ship
	install -m 644 completions/ship.zsh $(ZSHCOMPDIR)/_ship
	install -m 644 completions/ship.fish $(FISHCOMPDIR)/ship.fish

uninstall:
	rm -f $(BINDIR)/ship $(MANDIR)/ship.1 $(BASHCOMPDIR)/ship $(ZSHCOMPDIR)/_ship $(FISHCOMPDIR)/ship.fish