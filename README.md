# gomod-age

A CI gate that checks whether Go module dependencies have been published long enough. Helps guard against supply chain attacks by enforcing a minimum release age on new or updated dependencies.

## Install

```bash
go install github.com/fchimpan/gomod-age@latest
```

## Usage

```bash
# Check all dependencies (default)
gomod-age

# Only check dependencies changed from a base branch
gomod-age -base origin/main

# Custom threshold (default: 3d)
gomod-age -age 7d

# Include indirect dependencies
gomod-age -indirect

# JSON output
gomod-age -json

# Ignore specific modules
gomod-age -ignore "github.com/my-org/*"
```

### Exit codes

| Code | Meaning |
|------|---------|
| `0` | All dependencies pass (or no changes detected in diff mode) |
| `1` | One or more violations found |
| `2` | Tool error (invalid flags, proxy errors, network failure, etc.) |

Proxy errors always exit `2`, even if some modules have violations.

## Flags

| Flag | Default | Description |
|------|---------|-------------|
| `-base` | | Git ref to diff `go.mod` against (omit to check all) |
| `-age` | `3d` | Minimum release age (`3d`, `72h`) |
| `-indirect` | `false` | Include indirect dependencies |
| `-ignore` | | Comma-separated glob patterns (same syntax as `GOPRIVATE`). Appended to config file ignore list. |
| `-json` | `false` | Output in JSON format |
| `-config` | `.gomod-age.json` | Config file path |
| `-concurrency` | `10` | Number of concurrent proxy queries |

`GOPRIVATE` is automatically added to the ignore list. `GOPROXY` fallback chain is respected (comma = 404/410 fallthrough, pipe = any error fallthrough).

## Config file

`.gomod-age.json`:

```json
{
  "age": "7d",
  "indirect": true,
  "ignore": ["github.com/my-org/*"],
  "allow": [
    {
      "module": "github.com/new-lib/foo",
      "version": "v1.2.0",
      "reason": "reviewed in PR #42"
    }
  ]
}
```

The `-ignore` flag appends to this list (does not replace it).

Allow entries match exact module@version. When the version changes, the age check applies again.

## CI

### GitHub Actions

```yaml
- uses: actions/checkout@34e114876b0b11c390a56381ad16ebd13914f8d5 # v4.3.1
  with:
    fetch-depth: 0
- uses: actions/setup-go@40f1582b2485089dde7abd97c1529aa768e1baff # v5.6.0
  with:
    go-version-file: go.mod
- run: go install github.com/fchimpan/gomod-age@latest
- run: gomod-age -base origin/${{ github.base_ref }}
```

## License

MIT
