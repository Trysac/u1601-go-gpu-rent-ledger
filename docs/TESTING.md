# Testing

## Running

```sh
go run ./scripts/check                               # every quality gate; `make ci` does the same
go test -cover .                                     # only the tests, with coverage
go test -run '^$' -fuzz FuzzReadRequests -fuzztime 60s .   # search for new failing inputs
```

The gates run the fuzz test with its fixed seeds only. The 60-second search is a manual step.

## Policy

- Statement coverage of the library must stay at or above 80%; the gate fails below it.
- Tests live in package `gogpurentledger_test` and use the public API.
- Expected results are exact fractions worked out by hand, with the calculation in a comment.
- Tests use no network, no clock, no GPU and no real model. All data is made up.

## Layout

| File | Content |
|---|---|
| `gogpurentledger_test.go` | Reading, analysis, break-even point and `FuzzReadRequests`. |
| `report_test.go` | Report formats, options and exit codes, the built executable, and the examples of the README. |
| `testdata/` | The example files that the tests and the README share. |

After changing the output or `testdata/`, update the README: its tests run each `console` command and
the Go program, and compare the result with the text shown.
