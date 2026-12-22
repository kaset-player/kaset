.PHONY: build run test test-int lint fmt install dist-linux dist-windows

PREFIX ?= /usr/local
BINDIR ?= $(PREFIX)/bin
RELEASE ?= 0.3.1

build:
	go build -ldflags="-X github.com/kaset-player/kaset/internal/core/version.Number=$(RELEASE)" -o bin/kaset ./cmd/kaset

run:
	go run -ldflags="-X github.com/kaset-player/kaset/internal/core/version.Number=$(RELEASE)" ./cmd/kaset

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

dist-linux:
	bash packaging/dist-linux.sh "$(RELEASE)"

dist-windows:
	bash packaging/windows/build.sh "$(RELEASE)"
