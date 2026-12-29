# Agent Development Guide

Guidance for AI coding agents working on `fob`.

## Commands

Use the `justfile` recipes (tools are pinned in `tools.mod`):

- **Test:** `just test` (runs with `-race`) or `just test <regex>`
- **Lint:** `just lint` (`golangci-lint run ./...`)
- **Format:** `just fmt` (`gofumpt`, `goimports`, `golines`)
- **Vulnerability check:** `just vulncheck` (`govulncheck ./...`)
- **Pre-commit:** `just pre-commit` (`pre-commit run`)
- **Build:** `just build`

Always run `just fmt`, `just lint`, and `just test` before finishing a change.

## Go Conventions

- Target Go 1.27+ idioms; keep functions small, cohesive, and shallowly nested with early returns.
- Return explicit errors with context (`fmt.Errorf("...: %w", err)`); never swallow errors silently, and never include secrets, raw OTP URIs, or backup payloads in error messages.
- Avoid unnecessary abstractions, global mutable state, or new dependencies when the standard library suffices.
- Write table-driven tests; use `t.Helper()` in helpers and `t.TempDir()` for filesystem tests.
- Keep comments focused on _why_, not _what_, and preserve existing docstrings/comments unrelated to your change.

## Docs

- Whenever you update `README.md`, apply the same changes to all translated READMEs in `i18n/README.*.md` so they stay in sync.
