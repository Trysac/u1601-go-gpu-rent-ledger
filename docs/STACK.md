# Stack

## Used

| Tool | Why |
|---|---|
| Go >= 1.23 | Oldest supported release line; one toolchain covers build, test and format. |
| Go modules | Built-in dependency management; the module has no dependencies. |
| gofmt + go vet | The canonical formatter and static checks. |
| go test (race detector, cover) | Built-in tests, race detection and coverage. |
| math/big | Exact rational arithmetic for monetary and time calculations. |
| govulncheck | Official scanner for vulnerabilities reachable from the code. |
| gitleaks | Secret scanning locally and in CI. |
| GitHub Actions + Dependabot | Thin CI wrapper over the local gates; weekly dependency updates. |
| Makefile / `make ci` | Thin local gate wrapper used by the documented verification command. |

## Discarded

| Tool | Why not |
|---|---|
| golangci-lint | Large external tool; `go vet` is enough for a small library. |
| testify | The standard `testing` package keeps the module dependency-free. |
