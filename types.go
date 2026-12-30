package gogpurentledger

import (
	"fmt"
	"math/big"
	"time"
)

// Rental is one period in which a GPU was rented. End is after Start and
// HourlyPrice is not nil.
type Rental struct {
	ID          string
	Start       time.Time
	End         time.Time
	HourlyPrice *big.Rat
}

// Request is one inference request. End is not before Start. InputTokens and
// CachedTokens are read and validated, but no figure of the report uses them.
type Request struct {
	ID           string
	Start        time.Time
	End          time.Time
	InputTokens  int64
	OutputTokens int64
	CachedTokens int64
}

// Figures holds the exact results for one rental or for all of them. Times are
// in seconds. StartupTime, BusyTime and IdleTime add up to the rented time.
type Figures struct {
	Cost         *big.Rat
	StartupTime  *big.Rat // from the start of the rental to its first request
	BusyTime     *big.Rat // at least one request was running
	IdleTime     *big.Rat // after the first request, with none running
	Requests     int
	OutputTokens *big.Int

	CostPerRequest             *big.Rat // nil without requests
	CostPerMillionOutputTokens *big.Rat // nil without output tokens
}

// IdleShare returns the idle time divided by the rented time, from 0 to 1. It
// is zero when nothing was rented.
func (f Figures) IdleShare() *big.Rat {
	rented := f.rentedTime()
	if rented.Sign() == 0 {
		return new(big.Rat)
	}
	return rented.Quo(f.IdleTime, rented)
}

func (f Figures) rentedTime() *big.Rat {
	rented := new(big.Rat).Add(f.StartupTime, f.BusyTime)
	return rented.Add(rented, f.IdleTime)
}

// RentalReport holds the figures of one rental.
type RentalReport struct {
	Rental Rental
	Figures
}

// Report is the result of Analyze.
type Report struct {
	Rentals []RentalReport // in input order
	Orphans []Request      // requests inside no rental, in input order
	Total   Figures

	// BreakEven is printed when it is set. Analyze leaves it nil; the function
	// BreakEven computes it from a price file.
	BreakEven *BreakEvenPoint
}

// LineError reports the input line, counted from 1, that could not be read.
type LineError struct {
	Line int
	Err  error
}

func (e *LineError) Error() string {
	return fmt.Sprintf("line %d: %v", e.Line, e.Err)
}

// Unwrap returns the cause.
func (e *LineError) Unwrap() error {
	return e.Err
}
