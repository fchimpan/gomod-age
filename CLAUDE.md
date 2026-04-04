## What is this project?
A standalone CLI tool that audits Go module dependencies (`go.mod`) and enforces a **minimum release age** policy. By default, it checks only dependencies that changed compared to a base git ref. If any changed dependency was published less than a configurable threshold (default: 3 days), the tool exits non-zero, acting as a CI gate against supply chain attacks.

## Background & Motivation
- Supply chain attacks often involve publishing malicious versions of packages that get adopted quickly before detection. Most are discovered within days.
- npm/pnpm have `minimumReleaseAge`, Renovate has `minimumReleaseAge`, but **Go has no equivalent standalone tool** as of 2026-04.
- Go's official tooling has a proposal ([golang/go#76485](https://github.com/golang/go/issues/76485)) for "dependency cooldown" but it is unimplemented.
- This tool fills the gap: a CI-friendly audit gate for `go.mod` dependencies.

## Design Philosophy
- **CI-first** — Primary use case is PR-level dependency auditing. Diff mode by default, full audit with `--all`.
- **Single responsibility** — Check dependency release age. Nothing else.
- **Non-destructive** — Read-only. Never modifies any files.
- **Low friction** — Diff mode means no need to allowlist existing dependencies on adoption. GOPRIVATE auto-detected. GOPROXY respected.
- **Transparent** — Show module path, version, publish date, and time remaining.

## Architecture

```
main.go (CLI, flag parsing, orchestration)
  -> internal/config     Config file (.gomod-age.yaml) + flag merging
  -> internal/diff       go.mod diff detection (git show base:go.mod vs current)
  -> internal/resolver   go list -m -json all → []Module
  -> internal/checker    Concurrent proxy queries + age policy enforcement
  -> internal/proxy      HTTP client for proxy.golang.org (or GOPROXY)
  -> internal/reporter   Text and JSON output
```

## Key Design Decisions

1. **Diff mode by default** — Only check added/updated dependencies, not the entire tree. Aligns with how npm/pnpm handle minimumReleaseAge. Full audit available with `--all`.
2. **Use Go module proxy API, not git history** — `proxy.golang.org` provides authoritative publish timestamps. Git tag dates can be backdated.
3. **GOPRIVATE auto-detection** — Automatically ignore private modules to avoid proxy 404 errors.
4. **GOPROXY support** — Respect the first usable proxy from GOPROXY env var.
5. **Proxy errors exit 2** — Network failures should not silently pass CI.
6. **Config file with allow list** — `.gomod-age.yaml` for team-shared policy. Allow entries are module@version exact match, so version bumps re-trigger checks.
7. **No subcommands** — Single command with flags. Standard `flag` package, no cobra.

## CLI

```bash
gomod-age                          # diff mode (auto-detect base branch)
gomod-age --base origin/main      # diff against specific ref
gomod-age --all                   # full audit
gomod-age --all --min-age 7d      # custom threshold
gomod-age --format json           # JSON output
```

### Exit codes
- 0: pass (or no changes)
- 1: violations found
- 2: tool error

## Code Style
- Go 1.24+
- Prefer standard library (`net/http`, `encoding/json`, `flag`)
- Only external dependency: `gopkg.in/yaml.v3`
- Table-driven tests, `httptest.Server` for proxy tests
- `go vet ./...` clean

## Commands

```bash
go build -o gomod-age .
go test ./... -race
go vet ./...
```
