package gogpurentledger

import (
	"errors"
	"fmt"
	"io"
	"math/big"
	"strings"
	"time"
)

// PriceEntry is one line of the price file.
type PriceEntry struct {
	Date   time.Time
	Source string
	Price  *big.Rat // per million output tokens
}

// BreakEvenPoint is the answer of BreakEven and the price behind it.
type BreakEvenPoint struct {
	// TokensPerHour is the smallest whole number of output tokens per rented
	// hour that costs more at Price than the rented hour did.
	TokensPerHour *big.Int
	Price         PriceEntry
}

// BreakEven reads a per-token price file and returns the minimum output tokens
// per rented hour from which renting is cheaper than paying per token.
//
// Every line has a date (2026-01-31 or RFC 3339), a source without spaces and a
// decimal price per million output tokens. The entry with the latest date is
// used; the later line wins a tie. The cost of a rented hour is the total cost
// of the report divided by all rented hours, start-up and idle time included. A
// bad line returns a *LineError.
func BreakEven(report *Report, prices io.Reader) (*BreakEvenPoint, error) {
	latest, err := latestPrice(prices)
	if err != nil {
		return nil, err
	}
	hours := report.Total.rentedTime()
	if hours.Sign() == 0 {
		return nil, errors.New("there is no rented time to compare")
	}
	hours.Quo(hours, big.NewRat(3600, 1))

	exact := new(big.Rat).Quo(report.Total.Cost, hours)
	exact.Mul(exact, big.NewRat(1_000_000, 1))
	exact.Quo(exact, latest.Price)
	// At the exact quotient both cost the same, so cheaper starts just above it.
	tokens := new(big.Int).Quo(exact.Num(), exact.Denom())
	tokens.Add(tokens, big.NewInt(1))
	return &BreakEvenPoint{TokensPerHour: tokens, Price: *latest}, nil
}

func latestPrice(r io.Reader) (*PriceEntry, error) {
	var latest *PriceEntry
	err := eachLine(r, func(line string) error {
		fields := strings.Fields(line)
		if len(fields) != 3 {
			return fmt.Errorf("expected date, source and price, got %d fields", len(fields))
		}
		date, err := parseDate(fields[0])
		if err != nil {
			return err
		}
		price, err := parsePrice(fields[2])
		if err != nil {
			return fmt.Errorf("price: %w", err)
		}
		if latest == nil || !date.Before(latest.Date) {
			latest = &PriceEntry{Date: date, Source: fields[1], Price: price}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if latest == nil {
		return nil, errors.New("the price file has no entries")
	}
	return latest, nil
}

func parseDate(text string) (time.Time, error) {
	for _, layout := range []string{time.DateOnly, time.RFC3339} {
		if date, err := time.Parse(layout, text); err == nil {
			return date, nil
		}
	}
	return time.Time{}, fmt.Errorf("%q is not a date such as 2026-01-31", text)
}
