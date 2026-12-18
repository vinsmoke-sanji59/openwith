BIN     := build/openwith
GOFLAGS := -trimpath
PREFIX  ?= /usr/local

.PHONY: all build helper test fmt vet clean run install uninstall release

all: build

helper:
	@sh scripts/build-helper.sh

build: helper
	@mkdir -p build
	CGO_ENABLED=1 go build $(GOFLAGS) -o $(BIN) ./cmd/openwith
	@echo "built $(BIN)"

test:
	go test ./...

fmt:
	gofmt -w ./cmd ./internal

vet:
	go vet ./...

install: build
	install -d $(DESTDIR)$(PREFIX)/bin
	install -m 0755 $(BIN) $(DESTDIR)$(PREFIX)/bin/openwith
	@echo "installed $(DESTDIR)$(PREFIX)/bin/openwith"

uninstall:
	rm -f $(DESTDIR)$(PREFIX)/bin/openwith

clean:
	rm -rf build internal/helperasset/OpenWithHelper.app/Contents/MacOS internal/helperasset/OpenWithHelper.app/Contents/_CodeSignature internal/helperasset/OpenWithHelper.app/Contents/Info.plist

run: build
	./$(BIN)

phase0:
	@sh scripts/phase0-write.sh

release:
	@sh scripts/release.sh
