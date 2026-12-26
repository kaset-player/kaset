.PHONY: build build-gui build-all run test test-int lint fmt install install-gui dist-linux dist-windows

PREFIX ?= /usr/local
BINDIR ?= $(PREFIX)/bin
DATADIR ?= $(PREFIX)/share
RELEASE ?= 0.4.0
VERSION_LDFLAG = -X github.com/kaset-player/kaset/internal/core/version.Number=$(RELEASE)

build:
	CGO_ENABLED=0 go build -ldflags="$(VERSION_LDFLAG)" -o bin/kaset ./cmd/kaset

build-gui:
	CGO_ENABLED=1 go build -ldflags="$(VERSION_LDFLAG)" -o bin/kaset-gui ./cmd/kaset-gui

build-all: build build-gui

run:
	go run -ldflags="$(VERSION_LDFLAG)" ./cmd/kaset

test:
	go test ./... -race

test-int:
	go test -tags=integration ./...

lint:
	golangci-lint run

fmt:
	gofumpt -w .
	goimports -w .

install:
	@test -x bin/kaset || $(MAKE) build
	install -Dm755 bin/kaset "$(DESTDIR)$(BINDIR)/kaset"

install-gui:
	@test -x bin/kaset-gui || $(MAKE) build-gui
	install -Dm755 bin/kaset-gui "$(DESTDIR)$(BINDIR)/kaset-gui"
	install -Dm644 packaging/linux/kaset-gui.desktop "$(DESTDIR)$(DATADIR)/applications/kaset-gui.desktop"
	install -Dm644 packaging/linux/kaset-gui.png "$(DESTDIR)$(DATADIR)/icons/hicolor/256x256/apps/kaset-gui.png"

dist-linux:
	bash packaging/dist-linux.sh "$(RELEASE)"

dist-windows:
	bash packaging/windows/build.sh "$(RELEASE)"
