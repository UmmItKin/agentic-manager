# Build and run the agentic-manager TUI.

bin := "agentic-manager"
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

# What the pre-commit hook runs: gofmt check, vet, test
lint:
    .githooks/pre-commit

# golangci-lint with .golangci.yml (install it first: go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest)
golangci:
    golangci-lint run ./...

# Run lint and tests before every commit (once per clone)
hooks:
    git config core.hooksPath .githooks

# Everything to run before a commit
check: fmt vet test build

# Install the binary to ~/.local/bin
install: build
    install -m755 {{bin}} {{install_dir}}/{{bin}}

# Remove the build output
clean:
    rm -f {{bin}}

default: build
