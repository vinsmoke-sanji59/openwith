BIN     := build/openwith
HELPER  := build/OpenWithHelper.app
GOFLAGS := -trimpath

.PHONY: all build helper test fmt vet clean run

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

clean:
	rm -rf build

run: build
	./$(BIN)

phase0:
	@sh scripts/phase0-write.sh
