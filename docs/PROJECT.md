# Project record

## Objective

Works out what a rented GPU really cost per request and per million tokens, with its start-up and idle time.

## Scope

- In scope: the public API documented in [README.md](../README.md): reading, analysis, break-even point, the three report formats, `Run`, and the `cmd/gpu-rent-ledger` executable.
- In scope: JSON Lines input, exact arithmetic with `math/big.Rat`, overlapping-request merging, orphan reporting, break-even calculation, and table, JSON and Markdown report output.
- Out of scope: calling any provider, currency conversion, charts.

## Timeline

| Date | Event                                                 |
| ---- | ----------------------------------------------------- |
| 2026 | Repository created from the factory utility template. |

## Effort metrics

Measured values only; a value that has not been measured stays "pending measurement".

| Metric                  | Value               |
| ----------------------- | ------------------- |
| Tokens (input / output) | 1548087 / 74767     |
| Hours (human)           | pending measurement |
| Cost (USD)              | 0.1213              |
