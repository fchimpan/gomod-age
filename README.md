# gomod-age

A CI-friendly audit tool that enforces a **minimum release age** policy on Go module dependencies. If any newly added or updated dependency was published too recently (default: 3 days), the tool exits with a non-zero status code.

## Why?

Supply chain attacks on package registries often work by publishing a malicious version and hoping projects adopt it before anyone notices. Most malicious packages are discovered and removed within days.

The npm ecosystem has Renovate's `minimumReleaseAge` and `npm install --before`. Go has a [proposal (golang/go#76485)](https://github.com/golang/go/issues/76485) for dependency cooldown, but as of 2026-04 it is unimplemented. **gomod-age fills this gap** as a standalone audit gate.

This tool does **not** update dependencies, scan for vulnerabilities, or modify any files. It only answers one question: *"Are my changed dependencies old enough to trust?"*

## Install

```bash
go install github.com/fchimpan/gomod-age@latest
```

Or build from source:

```bash
git clone https://github.com/fchimpan/gomod-age.git
cd gomod-age
go build -o gomod-age .
```

## Usage

Run in any directory containing a `go.mod`:

```bash
# Default: check only dependencies changed from the base branch (auto-detects main/master)
gomod-age

# Specify the base branch explicitly
gomod-age --base origin/main

# Check ALL dependencies (full audit)
gomod-age --all

# Custom age threshold
gomod-age --min-age 7d

# Include indirect dependencies
gomod-age --include-indirect

# Ignore specific modules (GOPRIVATE-style glob patterns)
gomod-age --ignore "github.com/my-org/*,internal.example.com/*"

# JSON output
gomod-age --format json
```

### Diff mode (default)

By default, gomod-age compares your current `go.mod` against a base git ref and **only checks dependencies that were added or updated**. This means:

- Existing dependencies are not checked — they already passed when they were added
- Only your new changes are gated
- No need to allowlist the entire dependency tree on first adoption

The base ref is auto-detected (`origin/main` → `origin/master` → `main` → `master`). Use `--base` to override.

### Full audit mode (`--all`)

Use `--all` to check every dependency regardless of changes. Useful for:
- Initial setup / baseline audit
- Periodic full scans in CI
- Compliance checks

### Flags

| Flag | Default | Description |
|------|---------|-------------|
| `--base` | (auto-detect) | Git ref to compare `go.mod` against. |
| `--all` | `false` | Check all dependencies, not just changed ones. |
| `--config` | `.gomod-age.yaml` | Path to config file. |
| `--min-age` | `3d` | Minimum release age. Supports `Nd` (days) and Go duration strings (`72h`, `30m`). |
| `--include-indirect` | `false` | Also check indirect dependencies. |
| `--ignore` | (none) | Comma-separated module path patterns to skip. Uses Go's `path.Match` glob syntax, same as `GOPRIVATE`. |
| `--format` | `text` | Output format: `text` or `json`. |
| `--concurrency` | `10` | Number of concurrent proxy queries. |

Flags override values in the config file.

### Exit codes

| Code | Meaning |
|------|---------|
| 0 | All dependencies pass (or no changes detected) |
| 1 | One or more violations found |
| 2 | Tool error (invalid flags, network failure, proxy errors, etc.) |

### Environment variables

| Variable | Effect |
|----------|--------|
| `GOPRIVATE` | Patterns are automatically added to the ignore list. |
| `GOPROXY` | The first proxy URL is used instead of `proxy.golang.org`. `direct` and `off` entries are skipped. |

## Example output

### Text (default)

```
VIOLATIONS (1):
MODULE                                             VERSION      PUBLISHED              AGE        REMAINING
--------------------------------------------------------------------------------------------------------------
github.com/example/new-lib                         v0.2.0       2026-04-02T10:00:00Z   1d2h       1d21h

Summary: 3 passed, 1 violations, 0 skipped, 0 errors
```

### JSON

```json
{
  "violations": [
    {
      "module": "github.com/example/new-lib",
      "version": "v0.2.0",
      "publish_time": "2026-04-02T10:00:00Z",
      "age": "26h30m0s",
      "min_age": "72h0m0s",
      "remaining": "45h30m0s"
    }
  ],
  "passed": [...],
  "skipped": null
}
```

## Config file

Create `.gomod-age.yaml` in your project root. All settings are optional.

```yaml
min-age: 7d
include-indirect: false
ignore:
  - "github.com/my-org/*"
format: text
concurrency: 10

# Allow specific module@version to bypass the age check.
# Useful when intentionally adding a new dependency that is too recent.
# The allow entry only applies to the exact version — when the
# dependency is updated, it becomes subject to the age check again.
allow:
  - module: github.com/new-lib/foo
    version: v1.2.0
    reason: "reviewed in PR #42"
```

### Workflow: adding a new dependency

1. `go get github.com/new-lib/foo@v1.2.0`
2. CI fails because v1.2.0 was published today
3. Review the dependency, then add it to `.gomod-age.yaml`:
   ```yaml
   allow:
     - module: github.com/new-lib/foo
       version: v1.2.0
       reason: "reviewed in PR #42"
   ```
4. CI passes. When you later upgrade to v1.3.0, the allow entry no longer matches and the age check applies again.

## CI Integration

### GitHub Actions

```yaml
name: Dependency Audit
on: [pull_request]

jobs:
  gomod-age:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
        with:
          fetch-depth: 0  # needed for git diff against base branch
      - uses: actions/setup-go@v5
        with:
          go-version: "1.24"
      - run: go install github.com/fchimpan/gomod-age@latest
      - run: gomod-age --base origin/${{ github.base_ref }}
```

To capture structured output:

```yaml
      - run: gomod-age --base origin/${{ github.base_ref }} --format json > gomod-age-report.json
      - uses: actions/upload-artifact@v4
        if: failure()
        with:
          name: gomod-age-report
          path: gomod-age-report.json
```

For periodic full audits:

```yaml
name: Full Dependency Audit
on:
  schedule:
    - cron: "0 9 * * 1"  # every Monday 9am

jobs:
  gomod-age:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-go@v5
        with:
          go-version: "1.24"
      - run: go install github.com/fchimpan/gomod-age@latest
      - run: gomod-age --all
```

### GitLab CI

```yaml
gomod-age:
  stage: test
  image: golang:1.24
  script:
    - go install github.com/fchimpan/gomod-age@latest
    - gomod-age --base origin/$CI_MERGE_REQUEST_TARGET_BRANCH_NAME
  rules:
    - if: $CI_MERGE_REQUEST_IID
```

### Combining with other tools

gomod-age is designed to complement, not replace, existing tools:

```yaml
      # Vulnerability scanning
      - run: govulncheck ./...
      # Dependency age policy
      - run: gomod-age
      # License checking
      - run: go-licenses check ./...
```

## How it works

### Diff mode (default)

1. Reads `go.mod` from the base git ref (`git show {base}:go.mod`)
2. Compares with the current `go.mod` to find added or updated dependencies
3. Runs `go list -m -json all` to resolve full module metadata (replace directives, etc.)
4. For each changed module, queries the Go module proxy for the version publish timestamp
5. Reports violations if `now - publish_time < min-age`

### Full audit mode (`--all`)

1. Runs `go list -m -json all` to enumerate all dependencies
2. For each module, queries the Go module proxy
3. Reports violations

### What gets skipped

- **The main module** (your project itself)
- **Indirect dependencies** (unless `--include-indirect` is set)
- **Local replacements** (`replace` directives pointing to a local path)
- **Modules matching `--ignore` patterns or `GOPRIVATE`**
- **Modules in the `allow` list** (exact module@version match)

When a dependency has a `replace` directive pointing to another module+version, the replacement is checked instead.

## License

MIT
