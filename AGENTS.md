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

## Project Structure

- `cmd/fob/` — CLI entrypoint
- `app/` — CLI commands, flags, TUI, and app wiring (`app/testdata/` holds TUI golden files)
- `pkg/config/` — configuration, `otpauth://` / QR parsing, and multi-format backup import/export
- `internal/otp/` — TOTP code generation and Base32 secret validation
- `internal/vault/` — AES-256-GCM / Argon2id encrypted vault storage and operations
- `internal/apperr/`, `internal/localize/` — structured errors and localization
- `report/` — CLI output formatting

## Go Conventions

- Target Go 1.27+ idioms; keep functions small, cohesive, and shallowly nested with early returns.
- Return explicit errors with context (`fmt.Errorf("...: %w", err)`); never swallow errors silently, and never include secrets, raw OTP URIs, or backup payloads in error messages.
- Avoid unnecessary abstractions, global mutable state, or new dependencies when the standard library suffices.
- Write table-driven tests; use `t.Helper()` in helpers and `t.TempDir()` for filesystem tests.
- Keep comments focused on _why_, not _what_, and preserve existing docstrings/comments unrelated to your change.

## Git & Commits

- **No conventional commits** (do not use `feat:`, `fix:`, `chore:`, etc.).
- Write concise, **lowercase** imperative commit messages (e.g., `add multi-format import and export`).
