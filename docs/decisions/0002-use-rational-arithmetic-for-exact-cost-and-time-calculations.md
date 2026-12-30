# Use rational arithmetic for exact cost and time calculations

Status: accepted (generated, pending human review)

## Context

GPU rental costs involve hourly prices as decimal strings and time intervals. Floating point arithmetic could introduce rounding errors that accumulate, especially when computing cost per million tokens.

## Decision

All monetary and time calculations use math/big.Rat. Durations are kept in seconds as rational numbers and divided by 3600 when multiplied by an hourly price. Token totals use math/big.Int. Input decimals are checked before conversion, because big.Rat also accepts fractions, other bases and unlimited exponents. Rounding only occurs when formatting output for display.

## Consequences

Results are exact, without floating-point drift. The code is more verbose, and slower than floating point; its speed has not been measured.
