package gogpurentledger

import (
	"math/big"
	"sort"
	"time"
)

const nanosPerSecond = 1_000_000_000

// tally adds up whole nanoseconds and tokens; figures turns it into rationals.
type tally struct {
	cost                  *big.Rat
	startup, busy, rented *big.Int
	requests              int
	outputTokens          *big.Int
}

func newTally() *tally {
	return &tally{
		cost:         new(big.Rat),
		startup:      new(big.Int),
		busy:         new(big.Int),
		rented:       new(big.Int),
		outputTokens: new(big.Int),
	}
}

func (t *tally) add(other *tally) {
	t.cost.Add(t.cost, other.cost)
	t.startup.Add(t.startup, other.startup)
	t.busy.Add(t.busy, other.busy)
	t.rented.Add(t.rented, other.rented)
	t.requests += other.requests
	t.outputTokens.Add(t.outputTokens, other.outputTokens)
}

func (t *tally) figures() Figures {
	idle := new(big.Int).Sub(t.rented, t.startup)
	idle.Sub(idle, t.busy)
	f := Figures{
		Cost:         new(big.Rat).Set(t.cost),
		StartupTime:  seconds(t.startup),
		BusyTime:     seconds(t.busy),
		IdleTime:     seconds(idle),
		Requests:     t.requests,
		OutputTokens: new(big.Int).Set(t.outputTokens),
	}
	if t.requests > 0 {
		f.CostPerRequest = new(big.Rat).Quo(t.cost, big.NewRat(int64(t.requests), 1))
	}
	if t.outputTokens.Sign() > 0 {
		perToken := new(big.Rat).Quo(t.cost, new(big.Rat).SetInt(t.outputTokens))
		f.CostPerMillionOutputTokens = perToken.Mul(perToken, big.NewRat(1_000_000, 1))
	}
	return f
}

// Analyze computes the figures of every rental and their total.
//
// A request belongs to the first rental, in input order, that contains it from
// start to end. A request that no rental contains, even one that crosses the
// edge of a rental, goes to Report.Orphans and adds to no figure. Requests that
// overlap count once in the busy time. A rental without requests has all its
// time as start-up.
func Analyze(rentals []Rental, requests []Request) *Report {
	report := &Report{Rentals: make([]RentalReport, 0, len(rentals))}
	assigned := make([][]Request, len(rentals))
	for _, request := range requests {
		if i := findRental(rentals, request); i >= 0 {
			assigned[i] = append(assigned[i], request)
		} else {
			report.Orphans = append(report.Orphans, request)
		}
	}
	total := newTally()
	for i, rental := range rentals {
		sum := measure(rental, assigned[i])
		total.add(sum)
		report.Rentals = append(report.Rentals, RentalReport{Rental: rental, Figures: sum.figures()})
	}
	report.Total = total.figures()
	return report
}

func findRental(rentals []Rental, request Request) int {
	for i, rental := range rentals {
		if !request.Start.Before(rental.Start) && !request.End.After(rental.End) {
			return i
		}
	}
	return -1
}

func measure(rental Rental, requests []Request) *tally {
	sum := newTally()
	sum.rented = nanosBetween(rental.Start, rental.End)
	hours := seconds(sum.rented)
	hours.Quo(hours, big.NewRat(3600, 1))
	sum.cost.Mul(hours, rental.HourlyPrice)
	sum.requests = len(requests)
	if len(requests) == 0 {
		sum.startup.Set(sum.rented)
		return sum
	}

	sort.SliceStable(requests, func(a, b int) bool { return requests[a].Start.Before(requests[b].Start) })
	sum.startup = nanosBetween(rental.Start, requests[0].Start)
	covered := requests[0].Start // everything before this instant is counted
	for _, request := range requests {
		sum.outputTokens.Add(sum.outputTokens, big.NewInt(request.OutputTokens))
		from := request.Start
		if from.Before(covered) {
			from = covered
		}
		if request.End.After(from) {
			sum.busy.Add(sum.busy, nanosBetween(from, request.End))
			covered = request.End
		}
	}
	return sum
}

// nanosBetween is exact for any two dates; time.Duration stops at 292 years.
func nanosBetween(from, to time.Time) *big.Int {
	nanos := big.NewInt(to.Unix() - from.Unix())
	nanos.Mul(nanos, big.NewInt(nanosPerSecond))
	return nanos.Add(nanos, big.NewInt(int64(to.Nanosecond()-from.Nanosecond())))
}

func seconds(nanos *big.Int) *big.Rat {
	return new(big.Rat).SetFrac(nanos, big.NewInt(nanosPerSecond))
}
