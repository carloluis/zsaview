BIN     := zsaview
BINDIR  ?= $(HOME)/.local/bin
GO      ?= go
LDFLAGS :=

# Go adds -lobjc once per Objective-C cgo package (Fyne has several, plus the
# overlay); Apple's linker (Xcode 15+) then warns "ignoring duplicate libraries".
ifeq ($(shell uname -s),Darwin)
LDFLAGS += -extldflags=-Wl,-no_warn_duplicate_libraries
endif

.PHONY: all app build install test vet fmt check run sim overlay clean help

build: ## Build ./zsaview (default)
	$(GO) build -ldflags='$(LDFLAGS)' -o $(BIN) .

# install(1) replaces the file rather than overwriting it in place, which
# macOS code signing requires for a binary that may be running.
install: build ## Build and copy to ~/.local/bin (override with BINDIR=DIR)
	mkdir -p '$(BINDIR)'
	install -m 755 $(BIN) '$(BINDIR)/$(BIN)'

app: ## Build build/zsaview.app (macOS; set SIGN_IDENTITY to sign with a certificate)
	./scripts/bundle-macos.sh

test: ## Run the tests
	$(GO) test -ldflags='$(LDFLAGS)' ./...

vet: ## Run go vet
	$(GO) vet ./...

fmt: ## Format the Go code
	gofmt -w .

check: vet test ## Run vet and test

run: build ## Build and run (flags in ARGS="...")
	./$(BIN) $(ARGS)

# Simulated keyboard with a public Oryx layout; override with LAYOUT=hash/revision.
LAYOUT ?= Q5rEz/latest
sim: build ## Build and run with a simulated keyboard (LAYOUT=hash/revision, ARGS="...")
	./$(BIN) --sim --sim-firmware $(LAYOUT) $(ARGS)

overlay: build ## Build and run the overlay (ARGS="--overlay-pos top-right ...")
	./$(BIN) --overlay $(ARGS)

clean: ## Delete ./zsaview
	rm -f $(BIN)

all: test install app ## Run the tests, install the CLI and build the app
	@echo "CLI installed and App bundle completed successfully."

# Lists the targets that have a "##" description.
help: ## Show this help
	@awk -F ':.*## ' '/^[a-z]+:.*## / { printf "  make %-9s %s\n", $$1, $$2 }' $(MAKEFILE_LIST)
