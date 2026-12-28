set dotenv-load

APP := "fob"
REPO_OWNER := env_var_or_default("REPO_OWNER", "ayoisaiah")
REPO_BINARY_NAME := env_var_or_default("REPO_BINARY_NAME", "fob")
toolsmod := "-modfile=" + replace(justfile_directory(), "\\", "/") + "/tools.mod"
toolprefix := "go tool " + toolsmod
version := `git describe --tags --always --dirty 2>/dev/null || echo "dev"`

# Run all tests
test filter='.*':
	@tmp=$(mktemp -d) || exit 1; trap 'rm -rf "$tmp"' EXIT; \
	XDG_CONFIG_HOME="$tmp/config" XDG_DATA_HOME="$tmp/data" \
	go test ./... -race -coverprofile=coverage.out -coverpkg=./... -json -run={{filter}} 2>&1 | {{toolprefix}} gotestfmt -hide 'empty-packages'

[no-cd]
test-pkg filter='.*':
	@tmp=$(mktemp -d) || exit 1; trap 'rm -rf "$tmp"' EXIT; \
	XDG_CONFIG_HOME="$tmp/config" XDG_DATA_HOME="$tmp/data" \
	go test ./... -race -json -coverprofile=coverage.out -coverpkg=./... -run={{filter}} 2>&1 | {{toolprefix}} gotestfmt -hide 'empty-packages'

# Build native archives. Use GoReleaser’s own dependency graph to avoid glob conflicts.
goreleaser := "go run github.com/goreleaser/goreleaser/v2@v2.20.6"
release-snapshot:
	@{{goreleaser}} release --clean --skip=publish --snapshot

release:
	@{{goreleaser}} release --clean --skip=publish

alias i := install

install:
	@go mod download
	@go mod download {{toolsmod}}

add pkg:
	@go get -u {{pkg}}

add-tool tool:
	@go get {{toolsmod}} -tool {{tool}}

show-updates:
	@echo "# Main dependencies"
	@go list -u -f '{{"{{if (and (not (or .Main .Indirect)) .Update)}}{{.Path}}: {{.Version}} -> {{.Update.Version}}{{end}}"}}' -m all
	@echo ""
	@echo "# Tool dependencies"
	@go list {{toolsmod}} -u -f '{{"{{if (and (not (or .Main .Indirect)) .Update)}}{{.Path}}: {{.Version}} -> {{.Update.Version}}{{end}}"}}' -m all

update-deps:
	@go get -u ./...

update-tools:
	@go get {{toolsmod}} -u tool

update: && update-deps update-tools

tools:
	@go tool {{toolsmod}}

build:
	@go build -ldflags "-X github.com/ayoisaiah/fob/app.VersionString={{version}}" -o bin/{{APP}} ./cmd/fob

build-win:
	@go build -ldflags "-X github.com/ayoisaiah/fob/app.VersionString={{version}}" -o bin/{{APP}}.exe ./cmd/fob

lint:
	@{{toolprefix}} golangci-lint run ./...
	@LINT=$({{toolprefix}} -n golangci-lint); GOOS=windows "$LINT" run ./...

fmt:
	@{{toolprefix}} gofumpt -l -w .
	@{{toolprefix}} goimports -w .
	@{{toolprefix}} golines -w .

vulncheck:
	@{{toolprefix}} govulncheck ./...

pre-commit:
	@pre-commit run

clean:
	@rm -rf bin
	@go clean

scc:
	@{{toolprefix}} scc
