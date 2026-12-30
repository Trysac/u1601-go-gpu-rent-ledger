# go-gpu-rent-ledger

[![CI](https://github.com/Trysac/u1601-go-gpu-rent-ledger/actions/workflows/ci.yml/badge.svg)](https://github.com/Trysac/u1601-go-gpu-rent-ledger/actions)
[![Go Reference](https://pkg.go.dev/badge/github.com/Trysac/u1601-go-gpu-rent-ledger.svg)](https://pkg.go.dev/github.com/Trysac/u1601-go-gpu-rent-ledger)

Works out what a rented GPU really cost per request and per million tokens, with its start-up and idle time.

A GPU is paid by the hour, but models are compared by token. Leaving out the time a GPU spends
starting and waiting makes renting look cheaper than it is. This tool reads the rental periods and
the request log, counts overlapping requests once, and divides the whole bill by the work done.

## Installation

The module is installed from the repository (it is not published to a package registry):

```bash
git clone https://github.com/Trysac/u1601-go-gpu-rent-ledger
cd u1601-go-gpu-rent-ledger
go build ./cmd/gpu-rent-ledger
```

To use the library from another module, add it from the repository with
`go get github.com/Trysac/u1601-go-gpu-rent-ledger@main`.

## Usage

The input files hold one JSON object per line. The examples use the made-up files in
[testdata](testdata).

Rentals. The price is text, so that no digit is lost:

```json
{"id": "gpu-a", "start": "2026-01-01T10:00:00Z", "end": "2026-01-01T12:00:00Z", "hourly_price": "2.50"}
{"id": "gpu-b", "start": "2026-01-02T08:00:00Z", "end": "2026-01-02T08:30:00Z", "hourly_price": "1.20"}
```

Requests:

```json
{"id": "r1", "start": "2026-01-01T10:15:00Z", "end": "2026-01-01T10:45:00Z", "input_tokens": 90000, "output_tokens": 600000, "cached_tokens": 0}
{"id": "r2", "start": "2026-01-01T10:30:00Z", "end": "2026-01-01T11:00:00Z", "input_tokens": 80000, "output_tokens": 400000, "cached_tokens": 20000}
{"id": "r3", "start": "2026-01-01T11:30:00Z", "end": "2026-01-01T11:45:00Z", "input_tokens": 40000, "output_tokens": 250000, "cached_tokens": 0}
{"id": "r4", "start": "2026-01-02T09:00:00Z", "end": "2026-01-02T09:01:00Z", "input_tokens": 1000, "output_tokens": 5000, "cached_tokens": 0}
```

Prices of a provider that charges per token, only needed for the break-even point. Each line has a
date, a source without spaces and the price of a million output tokens. The latest date is used:

```txt
2026-01-01 example-provider 2.50
2026-02-01 example-provider 2.00
```

```console
$ go run ./cmd/gpu-rent-ledger --rentals testdata/rentals.txt --requests testdata/requests.txt --prices testdata/prices.txt
Rental  Cost    Start-up s  Busy s    Idle s    Idle %  Requests  Output tokens  Cost/request  Cost/M output
gpu-a   5.0000  900.000     3600.000  2700.000  37.50   3         1250000        1.666667      4.0000
gpu-b   0.6000  1800.000    0.000     0.000     0.00    0         0              n/a           n/a
Total   5.6000  2700.000    3600.000  2700.000  30.00   3         1250000        1.866667      4.4800

Requests outside every rental: 1
  r4: 2026-01-02T09:00:00Z to 2026-01-02T09:01:00Z, 5000 output tokens

Renting is cheaper from 1120001 output tokens per rented hour (2.00 per million output tokens, example-provider, 2026-02-01).
```

Without prices, as a Markdown table:

```console
$ go run ./cmd/gpu-rent-ledger --rentals testdata/rentals.txt --requests testdata/requests.txt --format markdown
| Rental | Cost | Start-up s | Busy s | Idle s | Idle % | Requests | Output tokens | Cost/request | Cost/M output |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| gpu-a | 5.0000 | 900.000 | 3600.000 | 2700.000 | 37.50 | 3 | 1250000 | 1.666667 | 4.0000 |
| gpu-b | 0.6000 | 1800.000 | 0.000 | 0.000 | 0.00 | 0 | 0 | n/a | n/a |
| Total | 5.6000 | 2700.000 | 3600.000 | 2700.000 | 30.00 | 3 | 1250000 | 1.866667 | 4.4800 |

Requests outside every rental: 1

- r4: 2026-01-02T09:00:00Z to 2026-01-02T09:01:00Z, 5000 output tokens
```

| Option | Meaning |
|---|---|
| `--rentals FILE` | Rental periods. Required. |
| `--requests FILE` | Request log. Required. |
| `--prices FILE` | Prices per token; adds the break-even point to the report. |
| `--format table\|json\|markdown` | Report format. The default is `table`. |
| `--max-idle 30%` | Exit with code 1 if a rental was idle for more than this share of its time. Not checked unless given. |

Exit codes: 0 success, 1 a rental is above `--max-idle` (the report is still printed), 2 bad
arguments, bad input or a report that could not be written.

The same from Go:

```go
package main

import (
	"fmt"
	"log"
	"strings"

	ledger "github.com/Trysac/u1601-go-gpu-rent-ledger"
)

func main() {
	rentals, err := ledger.ReadRentals(strings.NewReader(
		`{"id": "gpu-a", "start": "2026-01-01T10:00:00Z", "end": "2026-01-01T12:00:00Z", "hourly_price": "2.50"}`))
	if err != nil {
		log.Fatal(err)
	}
	requests, err := ledger.ReadRequests(strings.NewReader(
		`{"id": "r1", "start": "2026-01-01T10:15:00Z", "end": "2026-01-01T11:15:00Z", "input_tokens": 90000, "output_tokens": 1250000, "cached_tokens": 0}`))
	if err != nil {
		log.Fatal(err)
	}
	total := ledger.Analyze(rentals, requests).Total
	fmt.Println("cost:", total.Cost.FloatString(2))
	if total.CostPerMillionOutputTokens != nil { // nil when there are no output tokens
		fmt.Println("per million output tokens:", total.CostPerMillionOutputTokens.FloatString(2))
	}
}
```

```text
cost: 5.00
per million output tokens: 4.00
```

## What the figures mean

- **Cost**: rented time multiplied by the hourly price.
- **Start-up**: from the start of the rental to its first request. A rental without requests is all
  start-up, so `--max-idle` does not report it.
- **Busy**: time with at least one request running. Overlapping requests count once.
- **Idle**: the rest of the rental.
- **Cost per request** and **per million output tokens**: the whole cost, start-up and idle time
  included. Without requests or output tokens they are not available (`n/a`, or `null` in JSON),
  never zero.
- A request belongs to the first rental that contains it from start to end. A request outside every
  rental is listed apart and adds nothing to any total.
- **Break-even**: the smallest whole number of output tokens per rented hour from which the rentals,
  at their average cost per hour, are cheaper than buying those tokens.

Input and cached tokens are read and checked, but no figure uses them: the break-even point compares
output tokens only, so it favours the provider when that provider also charges for input.

## Public API

- `ReadRentals(r)` and `ReadRequests(r)` read the files above. A bad line returns a `*LineError` with
  `Line` and `Err`.
- `Analyze(rentals, requests)` returns a `Report` with one `RentalReport` per rental, a `Total` and
  the `Orphans`, the requests outside every rental.
- `BreakEven(report, prices)` reads a price file and returns a `BreakEvenPoint`. Store it in
  `Report.BreakEven` to include it in the printed report.
- `FormatTable(report)`, `FormatMarkdown(report)` and `FormatJSON(report)` print the same figures.
- `Run(args, stdin, stdout, stderr) int` runs the command line and returns the exit code.

Money, times and token totals are exact (`math/big`); they are rounded only when printed.

Limits: one currency per project, no currency conversion, no calls to providers, no charts, and no
line longer than 1 MiB. Security notes are in [docs/SECURITY.md](docs/SECURITY.md).

## How to verify

```bash
go run ./scripts/check
```

It runs every quality gate, tests included; `make ci` does the same. The tests run the commands and
the Go program of this page and compare what they print. [docs/TESTING.md](docs/TESTING.md) says how
to run only the tests or the fuzz test.

## License

MIT
