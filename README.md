# gomod-age

A CI gate that checks whether Go module dependencies have been published long enough. Helps guard against supply chain attacks by enforcing a minimum release age on new or updated dependencies.

## Install

```bash
go install github.com/fchimpan/gomod-age/cmd/gomod-age@latest
```

## Usage

```bash
# Check dependencies changed from the base branch (default)
gomod-age

# Specify base branch
gomod-age --base origin/main

# Check all dependencies
gomod-age --all

# Custom threshold (default: 3d)
gomod-age --min-age 7d

# JSON output
gomod-age --format json
```

Exit codes: `0` pass, `1` violations found, `2` tool error.

## Flags

| Flag | Default | Description |
|------|---------|-------------|
| `--base` | auto-detect | Git ref to diff `go.mod` against |
| `--all` | `false` | Check all dependencies |
| `--min-age` | `3d` | Minimum release age (`3d`, `72h`) |
| `--include-indirect` | `false` | Include indirect dependencies |
| `--ignore` | | Comma-separated glob patterns (same syntax as `GOPRIVATE`) |
| `--format` | `text` | `text` or `json` |
| `--config` | `.gomod-age.yaml` | Config file path |

`GOPRIVATE` is automatically added to the ignore list. `GOPROXY` is respected.

## Config file

`.gomod-age.yaml`:

```yaml
min-age: 7d
ignore:
  - "github.com/my-org/*"
allow:
  - module: github.com/new-lib/foo
    version: v1.2.0
    reason: "reviewed in PR #42"
```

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
- run: go install github.com/fchimpan/gomod-age/cmd/gomod-age@latest
- run: gomod-age --base origin/${{ github.base_ref }}
```

## License

MIT
