BIN     := zsaview
GO      ?= go
LDFLAGS :=

# Go adds -lobjc once per Objective-C cgo package (Fyne has several, plus the
# overlay); Apple's linker (Xcode 15+) then warns "ignoring duplicate libraries".
ifeq ($(shell uname -s),Darwin)
LDFLAGS += -extldflags=-Wl,-no_warn_duplicate_libraries
endif

.PHONY: app build test vet fmt check run sim overlay clean

build:
	$(GO) build -ldflags='$(LDFLAGS)' -o $(BIN) .

app:
	./scripts/bundle-macos.sh

test:
	$(GO) test -ldflags='$(LDFLAGS)' ./...

vet:
	$(GO) vet ./...

fmt:
	gofmt -w .

check: vet test

run: build
	./$(BIN) $(ARGS)

# Simulated keyboard with a public Oryx layout; override with LAYOUT=hash/revision.
LAYOUT ?= Q5rEz/latest
sim: build
	./$(BIN) --sim --sim-firmware $(LAYOUT) $(ARGS)

overlay: build
	./$(BIN) --overlay $(ARGS)

clean:
	rm -f $(BIN)
