.PHONY: build run test test-int lint fmt install dist-linux dist-windows

PREFIX ?= /usr/local
BINDIR ?= $(PREFIX)/bin
RELEASE ?= 0.1.0-26

build:
	go build -o bin/kaset ./cmd/kaset

run:
	go run ./cmd/kaset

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
