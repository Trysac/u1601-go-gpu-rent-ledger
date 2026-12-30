# Architecture

Package `gogpurentledger`, import path `github.com/Trysac/u1601-go-gpu-rent-ledger`. Data goes one
way: read, analyze, print.

| File | Content |
|---|---|
| `types.go` | Exported types: input records, figures, report and `LineError`. |
| `read.go` | `ReadRentals`, `ReadRequests`, the line reader and the decimal parser. |
| `analyze.go` | `Analyze`: assigns requests to rentals and computes the figures. |
| `breakeven.go` | `BreakEven` and the price file. |
| `format.go` | Table, Markdown and JSON output, from the same rounded texts. |
| `run.go` | `Run`: options, files and exit codes. |
| `cmd/gpu-rent-ledger/main.go` | Calls `Run`. |

## Design decisions

1. **Exact numbers.** Money, seconds and results are `*big.Rat` and token totals `*big.Int`; see
   [ADR 0002](decisions/0002-use-rational-arithmetic-for-exact-cost-and-time-calculations.md). Times
   are subtracted as Unix seconds and nanoseconds, because `time.Duration` stops at 292 years.
2. **Prices are plain decimals.** Text such as `1/3`, `0x10` or `1e999999999`, which `big.Rat` would
   accept, is refused. The last one would also need an enormous amount of memory.
3. **A value that does not exist is nil**, so a rental without output cannot look free.
4. **A request belongs to the first rental, in input order, that contains it completely.** Otherwise
   it is an orphan. Splitting a request between rentals would need to guess where its tokens went.
5. **Figures are formatted once.** The three outputs print the same texts, so they cannot differ.
6. **The idle limit is only checked when it is given**, and for each rental on its own: an average
   would hide one idle GPU among busy ones.
