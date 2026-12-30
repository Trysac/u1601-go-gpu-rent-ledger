package gogpurentledger_test

import (
	"errors"
	"fmt"
	"io"
	"math/big"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	ledger "github.com/Trysac/u1601-go-gpu-rent-ledger"
)

func rat(t testing.TB, text string) *big.Rat {
	t.Helper()
	value, ok := new(big.Rat).SetString(text)
	if !ok {
		t.Fatalf("bad number %q in the test", text)
	}
	return value
}

func wantRat(t *testing.T, name string, got *big.Rat, want string) {
	t.Helper()
	if want == "" {
		if got != nil {
			t.Errorf("%s = %s, want not available", name, got.RatString())
		}
		return
	}
	if got == nil || got.Cmp(rat(t, want)) != 0 {
		t.Errorf("%s = %v, want %s", name, got, want)
	}
}

// wantFigures compares exact values; "" means not available.
func wantFigures(t *testing.T, got ledger.Figures, cost, startup, busy, idle string, requests int, output, perRequest, perMillion string) {
	t.Helper()
	wantRat(t, "Cost", got.Cost, cost)
	wantRat(t, "StartupTime", got.StartupTime, startup)
	wantRat(t, "BusyTime", got.BusyTime, busy)
	wantRat(t, "IdleTime", got.IdleTime, idle)
	wantRat(t, "CostPerRequest", got.CostPerRequest, perRequest)
	wantRat(t, "CostPerMillionOutputTokens", got.CostPerMillionOutputTokens, perMillion)
	if got.Requests != requests || got.OutputTokens.String() != output {
		t.Errorf("requests, output tokens = %d, %s, want %d, %s", got.Requests, got.OutputTokens, requests, output)
	}
}

func rentalLine(id, start, end, price string) string {
	return fmt.Sprintf(`{"id":%q,"start":%q,"end":%q,"hourly_price":%q}`+"\n", id, start, end, price)
}

func requestLine(id, start, end string, output int64) string {
	return fmt.Sprintf(`{"id":%q,"start":%q,"end":%q,"input_tokens":1,"output_tokens":%d,"cached_tokens":0}`+"\n", id, start, end, output)
}

func analyze(t *testing.T, rentals, requests string) *ledger.Report {
	t.Helper()
	parsedRentals, err := ledger.ReadRentals(strings.NewReader(rentals))
	if err != nil {
		t.Fatal(err)
	}
	parsedRequests, err := ledger.ReadRequests(strings.NewReader(requests))
	if err != nil {
		t.Fatal(err)
	}
	return ledger.Analyze(parsedRentals, parsedRequests)
}

func TestReadRentals(t *testing.T) {
	text := "\ufeff" + rentalLine("a", "2026-01-01T10:00:00Z", "2026-01-01T11:00:00.5+01:00", "2.50")
	text = strings.Replace(text, "10:00:00Z", "09:00:00Z", 1) + "\r\n  \n" +
		`{"id":"b","start":"2026-01-01T10:00:00Z","end":"2026-01-01T11:00:00Z","hourly_price":"3","region":"x"}`
	got, err := ledger.ReadRentals(strings.NewReader(text))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].ID != "a" || got[1].ID != "b" {
		t.Fatalf("got %+v", got)
	}
	wantRat(t, "HourlyPrice", got[0].HourlyPrice, "5/2")
	if want := time.Date(2026, 1, 1, 10, 0, 0, 500_000_000, time.UTC); !got[0].End.Equal(want) {
		t.Errorf("End = %v, want %v", got[0].End, want)
	}
}

func TestReadRequests(t *testing.T) {
	got, err := ledger.ReadRequests(strings.NewReader(
		`{"id":"r","start":"2026-01-01T10:00:00Z","end":"2026-01-01T10:00:00Z","input_tokens":3,"output_tokens":2,"cached_tokens":1}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].InputTokens != 3 || got[0].OutputTokens != 2 || got[0].CachedTokens != 1 {
		t.Fatalf("got %+v", got)
	}
}

func TestBadLinesReturnLineError(t *testing.T) {
	const from, to = "2026-01-01T10:00:00Z", "2026-01-01T11:00:00Z"
	goodRental, goodRequest := rentalLine("ok", from, to, "1"), requestLine("ok", from, to, 1)
	rentals := func(text string) error { _, err := ledger.ReadRentals(strings.NewReader(text)); return err }
	requests := func(text string) error { _, err := ledger.ReadRequests(strings.NewReader(text)); return err }
	price := func(value string) string { return rentalLine("a", from, to, value) }
	tests := []struct {
		name  string
		read  func(string) error
		first string
		bad   string
		cause string
	}{
		{"not JSON", rentals, goodRental, "{", "invalid JSON"},
		{"two values", rentals, goodRental, `{} {}`, "invalid JSON"},
		{"null", rentals, goodRental, "null", "id is missing"},
		{"repeated rental", rentals, goodRental, goodRental, `id "ok" is repeated`},
		{"bad start", rentals, goodRental, rentalLine("a", "yesterday", to, "1"), "start:"},
		{"bad end", rentals, goodRental, rentalLine("a", from, "", "1"), "end:"},
		{"empty rental", rentals, goodRental, rentalLine("a", from, from, "1"), "end must be after start"},
		{"no price", rentals, goodRental, `{"id":"a","start":"` + from + `","end":"` + to + `"}`, "hourly_price is missing"},
		{"number as price", rentals, goodRental, `{"id":"a","hourly_price":2.5}`, "invalid JSON"},
		{"fraction", rentals, goodRental, price("1/3"), "plain decimal"},
		{"hexadecimal", rentals, goodRental, price("0x10"), "plain decimal"},
		{"huge exponent", rentals, goodRental, price("1e999999999"), "plain decimal"},
		{"negative price", rentals, goodRental, price("-1"), "plain decimal"},
		{"long price", rentals, goodRental, price(strings.Repeat("9", 41)), "at most 40"},
		{"zero price", rentals, goodRental, price("0.00"), "above zero"},
		{"long line", rentals, goodRental, strings.Repeat("x", 1<<20+1), "longer than"},
		{"request not JSON", requests, goodRequest, "[]", "invalid JSON"},
		{"repeated request", requests, goodRequest, goodRequest, "is repeated"},
		{"ends before start", requests, goodRequest, requestLine("a", to, from, 1), "end must not be before start"},
		{"negative tokens", requests, goodRequest, requestLine("a", from, to, -1), "output_tokens must not be negative"},
		{"missing tokens", requests, goodRequest, strings.Replace(requestLine("a", from, to, 1), `"cached_tokens"`, `"other"`, 1), "cached_tokens is missing"},
		{"too many tokens", requests, goodRequest, strings.Replace(requestLine("a", from, to, 1), `"output_tokens":1`, `"output_tokens":9223372036854775808`, 1), "invalid JSON"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var lineError *ledger.LineError
			if err := test.read(test.first + test.bad); !errors.As(err, &lineError) {
				t.Fatalf("got %v, want a *LineError", err)
			}
			if lineError.Line != 2 {
				t.Errorf("Line = %d, want 2", lineError.Line)
			}
			if !strings.Contains(lineError.Err.Error(), test.cause) {
				t.Errorf("Err = %q, want it to mention %q", lineError.Err, test.cause)
			}
		})
	}
}

func TestReadFailureIsNotBlamedOnALine(t *testing.T) {
	broken := errors.New("disk removed")
	_, err := ledger.ReadRentals(io.MultiReader(strings.NewReader(`{"id":`), iotest.ErrReader(broken)))
	var lineError *ledger.LineError
	if !errors.Is(err, broken) || errors.As(err, &lineError) {
		t.Fatalf("got %v, want the read error itself", err)
	}
}

func TestOverlappingRequestsDoNotInflateBusyTime(t *testing.T) {
	// Out of order on purpose. "long" covers "inside"; "late" overlaps the end
	// of "long"; "next" touches the end of "late". Together: 10:10 to 10:45.
	report := analyze(t, rentalLine("a", "2026-01-01T10:00:00Z", "2026-01-01T11:00:00Z", "1"),
		requestLine("next", "2026-01-01T10:40:00Z", "2026-01-01T10:45:00Z", 1)+
			requestLine("late", "2026-01-01T10:25:00Z", "2026-01-01T10:40:00Z", 1)+
			requestLine("inside", "2026-01-01T10:12:00Z", "2026-01-01T10:15:00Z", 1)+
			requestLine("long", "2026-01-01T10:10:00Z", "2026-01-01T10:30:00Z", 1))
	wantFigures(t, report.Rentals[0].Figures, "1", "600", "2100", "900", 4, "4", "1/4", "250000")
}

func TestRequestOutsideEveryRentalIsReported(t *testing.T) {
	report := analyze(t, rentalLine("a", "2026-01-01T10:00:00Z", "2026-01-01T11:00:00Z", "1"),
		requestLine("before", "2026-01-01T09:00:00Z", "2026-01-01T09:30:00Z", 7)+
			requestLine("crosses", "2026-01-01T10:59:00Z", "2026-01-01T11:00:01Z", 7)+
			requestLine("exact", "2026-01-01T10:00:00Z", "2026-01-01T11:00:00Z", 1000000))
	if len(report.Orphans) != 2 || report.Orphans[0].ID != "before" || report.Orphans[1].ID != "crosses" {
		t.Fatalf("Orphans = %+v", report.Orphans)
	}
	wantFigures(t, report.Total, "1", "0", "3600", "0", 1, "1000000", "1", "1")
}

func TestRequestGoesToTheFirstRentalThatContainsIt(t *testing.T) {
	report := analyze(t,
		rentalLine("a", "2026-01-01T10:00:00Z", "2026-01-01T11:00:00Z", "1")+
			rentalLine("b", "2026-01-01T10:00:00Z", "2026-01-01T12:00:00Z", "1"),
		requestLine("both", "2026-01-01T10:10:00Z", "2026-01-01T10:20:00Z", 1)+
			requestLine("only b", "2026-01-01T10:30:00Z", "2026-01-01T11:30:00Z", 1))
	if report.Rentals[0].Requests != 1 || report.Rentals[1].Requests != 1 {
		t.Fatalf("requests per rental = %d and %d, want 1 and 1", report.Rentals[0].Requests, report.Rentals[1].Requests)
	}
}

func TestRentalWithoutRequestsHasNoOutputCost(t *testing.T) {
	report := analyze(t, rentalLine("a", "2026-01-01T10:00:00Z", "2026-01-01T11:00:00Z", "3"), "")
	wantFigures(t, report.Rentals[0].Figures, "3", "3600", "0", "0", 0, "0", "", "")
	wantFigures(t, report.Total, "3", "3600", "0", "0", 0, "0", "", "")
	wantRat(t, "IdleShare", report.Total.IdleShare(), "0")
	if text := ledger.FormatTable(report); strings.Count(text, "n/a") != 4 {
		t.Errorf("want n/a for both costs of the rental and the total:\n%s", text)
	}

	// Requests without output have a cost each, but none per output token.
	report = analyze(t, rentalLine("a", "2026-01-01T10:00:00Z", "2026-01-01T11:00:00Z", "3"),
		requestLine("r", "2026-01-01T10:00:00Z", "2026-01-01T10:30:00Z", 0))
	wantFigures(t, report.Total, "3", "0", "1800", "1800", 1, "0", "3", "")
	wantRat(t, "IdleShare", report.Total.IdleShare(), "1/2")
}

func TestNothingToAnalyze(t *testing.T) {
	report := analyze(t, "", "")
	wantFigures(t, report.Total, "0", "0", "0", "0", 0, "0", "", "")
	wantRat(t, "IdleShare", report.Total.IdleShare(), "0")
}

func TestHandComputedCaseMatchesToTheCent(t *testing.T) {
	// gpu-a: 10:00 to 12:00 at 2.50 an hour = 2 h x 2.50 = 5.00.
	//   Start-up: 10:00 to 10:15 = 900 s.
	//   Busy: r1 and r2 overlap, 10:15 to 11:00 = 2700 s; r3, 11:30 to 11:45 =
	//   900 s; together 3600 s.
	//   Idle: 7200 - 900 - 3600 = 2700 s.
	//   Output: 600000 + 400000 + 250000 = 1250000 tokens.
	//   Per request: 5.00 / 3. Per million: 5.00 / 1.25 = 4.00.
	// gpu-b: 08:00 to 08:30 at 1.20 an hour = 0.60, all of it start-up (1800 s).
	// Total: 5.60; 5.60 / 3 per request; 5.60 / 1.25 = 4.48 per million.
	report := example(t)
	wantFigures(t, report.Rentals[0].Figures, "5", "900", "3600", "2700", 3, "1250000", "5/3", "4")
	wantFigures(t, report.Rentals[1].Figures, "0.60", "1800", "0", "0", 0, "0", "", "")
	wantFigures(t, report.Total, "5.60", "2700", "3600", "2700", 3, "1250000", "28/15", "4.48")
	if len(report.Orphans) != 1 || report.Orphans[0].ID != "r4" {
		t.Errorf("Orphans = %+v, want r4", report.Orphans)
	}
}

func TestResultsAreExact(t *testing.T) {
	// Three rentals of one nanosecond at 0.10 an hour. In floating point the sum
	// of the parts would not be the total.
	const from, to = "2026-01-01T10:00:00Z", "2026-01-01T10:00:00.000000001Z"
	report := analyze(t, rentalLine("a", from, to, "0.10")+rentalLine("b", from, to, "0.10")+rentalLine("c", from, to, "0.10"), "")
	wantRat(t, "Cost", report.Total.Cost, "3/36000000000000")

	// Longer than a time.Duration can hold (292 years): 1000 years are 365242
	// days here, and each hour costs 1.
	report = analyze(t, rentalLine("a", "1000-01-01T00:00:00Z", "2000-01-01T00:00:00Z", "1"), "")
	wantRat(t, "Cost", report.Total.Cost, "8765808")

	// The sum of the tokens is above the largest int64.
	report = analyze(t, rentalLine("a", from, "2026-01-01T11:00:00Z", "1"),
		requestLine("r1", from, to, 9223372036854775807)+requestLine("r2", from, to, 9223372036854775807))
	if got := report.Total.OutputTokens.String(); got != "18446744073709551614" {
		t.Errorf("OutputTokens = %s", got)
	}
}

func TestBreakEvenHours(t *testing.T) {
	report := example(t)
	// 5.60 for 2.5 rented hours = 2.24 an hour. At 2.00 per million that buys
	// exactly 1120000 tokens, so renting is cheaper from the next one.
	point, err := ledger.BreakEven(report, strings.NewReader(
		"2026-02-01T00:00:00Z provider-b 2.00\n\n2026-01-01 provider-a 9\n"))
	if err != nil {
		t.Fatal(err)
	}
	if point.TokensPerHour.String() != "1120001" || point.Price.Source != "provider-b" {
		t.Errorf("got %s tokens at the price of %s", point.TokensPerHour, point.Price.Source)
	}
	wantRat(t, "Price", point.Price.Price, "2")
	if !point.Price.Date.Equal(time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("Date = %v", point.Price.Date)
	}

	// 2.24 / 3.00 x 1000000 = 746666.67: the next whole number is enough. The
	// later line wins when two entries have the same date.
	point, err = ledger.BreakEven(report, strings.NewReader("2026-01-01 a 2\n2026-01-01 b 3\n"))
	if err != nil {
		t.Fatal(err)
	}
	if point.TokensPerHour.String() != "746667" || point.Price.Source != "b" {
		t.Errorf("got %s tokens at the price of %s", point.TokensPerHour, point.Price.Source)
	}
	if report.BreakEven != nil {
		t.Error("BreakEven must not change the report")
	}
}

func TestBreakEvenErrors(t *testing.T) {
	report := example(t)
	for _, bad := range []string{"2026-01-01 only-two", "someday a 1", "2026-01-01 a 1e3", "2026-01-01 a 0", "2026-01-01 a b 1"} {
		_, err := ledger.BreakEven(report, strings.NewReader("2026-01-01 a 1\n"+bad))
		var lineError *ledger.LineError
		if !errors.As(err, &lineError) || lineError.Line != 2 {
			t.Errorf("%q: got %v, want an error of line 2", bad, err)
		}
	}
	if _, err := ledger.BreakEven(report, strings.NewReader("\n")); err == nil {
		t.Error("a price file without entries must be an error")
	}
	if _, err := ledger.BreakEven(ledger.Analyze(nil, nil), strings.NewReader("2026-01-01 a 1")); err == nil {
		t.Error("a report without rented time must be an error")
	}
}

func FuzzReadRequests(f *testing.F) {
	f.Add(requestLine("a", "2026-01-01T10:00:00Z", "2026-01-01T10:00:01.5+05:00", 5))
	f.Add(requestLine("a", "2026-01-01T10:00:00Z", "2026-01-01T10:00:01Z", 5) + "\n\r\nnull")
	f.Add(requestLine("a", "2026-01-01T10:00:00Z", "2026-01-01T10:00:01Z", -5))
	f.Add("\ufeff{}")
	f.Add("{\"id\":\"\\u0000\"}\n[")
	f.Add("")
	f.Fuzz(func(t *testing.T, text string) {
		requests, err := ledger.ReadRequests(strings.NewReader(text))
		if err != nil {
			var lineError *ledger.LineError
			if !errors.As(err, &lineError) || lineError.Line < 1 || lineError.Line > strings.Count(text, "\n")+1 {
				t.Fatalf("got %v, want an error of a line of the input", err)
			}
			return
		}
		seen := map[string]bool{}
		for _, r := range requests {
			if r.ID == "" || seen[r.ID] || r.End.Before(r.Start) || r.InputTokens < 0 || r.OutputTokens < 0 || r.CachedTokens < 0 {
				t.Fatalf("accepted %+v", r)
			}
			seen[r.ID] = true
		}
		if report := ledger.Analyze(nil, requests); len(report.Orphans) != len(requests) {
			t.Fatalf("%d orphans of %d requests", len(report.Orphans), len(requests))
		}
	})
}
