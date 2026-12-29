GO ?= go
PREFIX ?= /usr/local
BINDIR ?= $(PREFIX)/bin

.PHONY: all build test vet check install uninstall clean

all: build

build:
	CGO_ENABLED=0 $(GO) build -buildvcs=false -trimpath -ldflags="-s -w" -o flysky .

test:
	$(GO) test ./...

vet:
	$(GO) vet ./...

check: test vet

install: build
	install -Dm755 flysky "$(DESTDIR)$(BINDIR)/flysky"

uninstall:
	rm -f "$(DESTDIR)$(BINDIR)/flysky"

clean:
	rm -f flysky
