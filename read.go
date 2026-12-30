package gogpurentledger

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"regexp"
	"strings"
	"time"
)

const (
	maxLineBytes    = 1 << 20
	maxDecimalBytes = 40
)

var decimalPattern = regexp.MustCompile(`^[0-9]+(\.[0-9]+)?$`)

// ReadRentals reads one rental per line as JSON: id, start and end (RFC 3339)
// and hourly_price, a decimal string above zero. Blank lines are skipped and
// unknown fields are ignored. A bad line returns a *LineError.
func ReadRentals(r io.Reader) ([]Rental, error) {
	var rentals []Rental
	seen := map[string]bool{}
	err := eachLine(r, func(line string) error {
		var raw struct {
			ID          string  `json:"id"`
			Start       string  `json:"start"`
			End         string  `json:"end"`
			HourlyPrice *string `json:"hourly_price"`
		}
		if err := json.Unmarshal([]byte(line), &raw); err != nil {
			return fmt.Errorf("invalid JSON: %w", err)
		}
		start, end, err := readSpan(seen, raw.ID, raw.Start, raw.End)
		if err != nil {
			return err
		}
		if !end.After(start) {
			return errors.New("end must be after start")
		}
		if raw.HourlyPrice == nil {
			return errors.New("hourly_price is missing")
		}
		price, err := parsePrice(*raw.HourlyPrice)
		if err != nil {
			return fmt.Errorf("hourly_price: %w", err)
		}
		rentals = append(rentals, Rental{ID: raw.ID, Start: start, End: end, HourlyPrice: price})
		return nil
	})
	if err != nil {
		return nil, err
	}
	return rentals, nil
}

// ReadRequests reads one request per line as JSON: id, start and end (RFC 3339)
// and the whole numbers input_tokens, output_tokens and cached_tokens. Every
// field is required, blank lines are skipped and unknown fields are ignored. A
// bad line returns a *LineError.
func ReadRequests(r io.Reader) ([]Request, error) {
	var requests []Request
	seen := map[string]bool{}
	err := eachLine(r, func(line string) error {
		var raw struct {
			ID           string `json:"id"`
			Start        string `json:"start"`
			End          string `json:"end"`
			InputTokens  *int64 `json:"input_tokens"`
			OutputTokens *int64 `json:"output_tokens"`
			CachedTokens *int64 `json:"cached_tokens"`
		}
		if err := json.Unmarshal([]byte(line), &raw); err != nil {
			return fmt.Errorf("invalid JSON: %w", err)
		}
		start, end, err := readSpan(seen, raw.ID, raw.Start, raw.End)
		if err != nil {
			return err
		}
		if end.Before(start) {
			return errors.New("end must not be before start")
		}
		request := Request{ID: raw.ID, Start: start, End: end}
		for _, field := range []struct {
			name  string
			value *int64
			into  *int64
		}{
			{"input_tokens", raw.InputTokens, &request.InputTokens},
			{"output_tokens", raw.OutputTokens, &request.OutputTokens},
			{"cached_tokens", raw.CachedTokens, &request.CachedTokens},
		} {
			if field.value == nil {
				return fmt.Errorf("%s is missing", field.name)
			}
			if *field.value < 0 {
				return fmt.Errorf("%s must not be negative", field.name)
			}
			*field.into = *field.value
		}
		requests = append(requests, request)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return requests, nil
}

// readSpan checks the fields that rentals and requests share.
func readSpan(seen map[string]bool, id, start, end string) (time.Time, time.Time, error) {
	var from, to time.Time
	if id == "" {
		return from, to, errors.New("id is missing")
	}
	if seen[id] {
		return from, to, fmt.Errorf("id %q is repeated", id)
	}
	seen[id] = true
	from, err := time.Parse(time.RFC3339, start)
	if err != nil {
		return from, to, fmt.Errorf("start: %w", err)
	}
	to, err = time.Parse(time.RFC3339, end)
	if err != nil {
		return from, to, fmt.Errorf("end: %w", err)
	}
	return from, to, nil
}

// eachLine calls handle for every line that is not blank and turns its error
// into a *LineError. A line above maxLineBytes is an error of that line.
func eachLine(r io.Reader, handle func(line string) error) error {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(nil, maxLineBytes)
	number := 0
	for scanner.Scan() {
		number++
		text := scanner.Text()
		if number == 1 {
			text = strings.TrimPrefix(text, "\ufeff")
		}
		text = strings.TrimSpace(text)
		if text == "" {
			continue
		}
		if err := handle(text); err != nil {
			if scanner.Err() != nil {
				break // the line is incomplete because reading failed
			}
			return &LineError{Line: number, Err: err}
		}
	}
	err := scanner.Err()
	if errors.Is(err, bufio.ErrTooLong) {
		return &LineError{Line: number + 1, Err: fmt.Errorf("longer than %d bytes", maxLineBytes)}
	}
	return err
}

// parseDecimal accepts plain digits with an optional fraction. big.Rat alone
// would also take fractions, hexadecimal and huge exponents.
func parseDecimal(text string) (*big.Rat, error) {
	if len(text) > maxDecimalBytes {
		return nil, fmt.Errorf("a decimal has at most %d characters", maxDecimalBytes)
	}
	if !decimalPattern.MatchString(text) {
		return nil, fmt.Errorf("%q is not a plain decimal such as 2.50", text)
	}
	value, ok := new(big.Rat).SetString(text)
	if !ok {
		return nil, fmt.Errorf("%q is not a number", text)
	}
	return value, nil
}

func parsePrice(text string) (*big.Rat, error) {
	price, err := parseDecimal(text)
	if err != nil {
		return nil, err
	}
	if price.Sign() == 0 {
		return nil, errors.New("must be above zero")
	}
	return price, nil
}
