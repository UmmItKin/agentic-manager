# Build and run the Claude session manager TUI.

bin := "claude-session"
install_dir := env_var_or_default("HOME", "") / ".local/bin"

# Build the binary (default)
build:
    go build -o {{bin}} .

# Build and run
run: build
    ./{{bin}}

# Run the tests
test:
    go test ./...

# Static checks
vet:
    go vet ./...

# Format the Go sources
fmt:
    gofmt -w *.go

# Everything to run before a commit
check: fmt vet test build

# Install the binary to ~/.local/bin
install: build
    install -m755 {{bin}} {{install_dir}}/{{bin}}

# Remove the build output
clean:
    rm -f {{bin}}

default: build
