
bin := "agentic-manager"
install_dir := env_var_or_default("HOME", "") / ".local/bin"

build:
    go build -o {{bin}} ./cmd/agentic-manager

run: build
    ./{{bin}}

test:
    go test ./...

vet:
    go vet ./...

fmt:
    gofmt -w .

lint:
    .githooks/pre-commit

golangci:
    golangci-lint run ./...

hooks:
    git config core.hooksPath .githooks

check: fmt vet test build

install: build
    install -m755 {{bin}} {{install_dir}}/{{bin}}

clean:
    rm -f {{bin}}

default: build
