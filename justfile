bin     := "zsaview"
bindir  := env("BINDIR", home_directory() / ".local/bin")
layout  := env("LAYOUT", "Q5rEz/latest")

# Go adds -lobjc once per Objective-C cgo package (Fyne has several, plus the
# overlay); Apple's linker (Xcode 15+) then warns "ignoring duplicate libraries".
ldflags := if os() == "macos" { "-extldflags=-Wl,-no_warn_duplicate_libraries" } else { "" }

# Recipes get their arguments as "$@", so quoted ones stay in one piece.
set positional-arguments

# Build ./zsaview (default)
build:
    go build -ldflags='{{ldflags}}' -o {{bin}} .

# install(1) replaces the file rather than overwriting it in place, which
# macOS code signing requires for a binary that may be running.

# Build and copy to ~/.local/bin (override with BINDIR=DIR just install)
install: build
    mkdir -p '{{bindir}}'
    install -m 755 {{bin}} '{{bindir}}/{{bin}}'

# Build build/zsaview.app (macOS; set SIGN_IDENTITY to sign with a certificate)
app:
    ./scripts/bundle-macos.sh

# Run the tests
test:
    go test -ldflags='{{ldflags}}' ./...

# Run go vet
vet:
    go vet ./...

# Format the Go code
fmt:
    gofmt -w .

# Run vet and test
check: vet test

# Build and run
run *args: build
    ./{{bin}} "$@"

# Build and run with a simulated keyboard (LAYOUT=hash/revision just sim)
sim *args: build
    ./{{bin}} --sim --sim-firmware '{{layout}}' "$@"

# Build and run the overlay
overlay *args: build
    ./{{bin}} --overlay "$@"

# Delete ./zsaview
clean:
    rm -f {{bin}}

# Run the tests, install the CLI and build the app
all: test install app