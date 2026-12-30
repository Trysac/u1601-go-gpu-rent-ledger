package gogpurentledger

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"math/big"
	"os"
	"strings"
)

// Exit codes of Run.
const (
	exitOK       = 0
	exitTooIdle  = 1
	exitBadInput = 2
)

type options struct {
	rentals, requests, prices string
	format                    func(*Report) (string, error)
	maxIdle                   *big.Rat // nil when the option was not given
}

// Run runs the command line and returns its exit code: 0 on success, 1 when
// --max-idle was given and the idle share of a rental is above it, and 2 for
// bad arguments, bad input or a report that could not be written. It reads
// nothing from stdin.
func Run(args []string, _ io.Reader, stdout, stderr io.Writer) int {
	opts, err := parseOptions(args, stderr)
	if errors.Is(err, flag.ErrHelp) {
		return exitOK
	}
	if err != nil {
		return fail(stderr, err)
	}
	report, err := load(opts)
	if err != nil {
		return fail(stderr, err)
	}
	text, err := opts.format(report)
	if err != nil {
		return fail(stderr, err)
	}
	if _, err := io.WriteString(stdout, text); err != nil {
		return fail(stderr, fmt.Errorf("cannot write the report: %w", err))
	}
	if opts.maxIdle != nil && warnTooIdle(report, opts.maxIdle, stderr) {
		return exitTooIdle
	}
	return exitOK
}

func fail(stderr io.Writer, err error) int {
	fmt.Fprintf(stderr, "gpu-rent-ledger: %v\n", err)
	return exitBadInput
}

func parseOptions(args []string, stderr io.Writer) (*options, error) {
	opts := &options{}
	flags := flag.NewFlagSet("gpu-rent-ledger", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.StringVar(&opts.rentals, "rentals", "", "rentals `FILE`, JSON Lines (required)")
	flags.StringVar(&opts.requests, "requests", "", "requests `FILE`, JSON Lines (required)")
	flags.StringVar(&opts.prices, "prices", "", "per-token price `FILE`; adds the break-even point")
	format := flags.String("format", "table", "output `FORMAT`: table, json or markdown")
	flags.Func("max-idle", "exit with 1 when a rental was idle above this `SHARE`, such as 30%", func(text string) error {
		share, err := parsePercent(text)
		opts.maxIdle = share
		return err
	})
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			flags.SetOutput(stderr)
			flags.Usage()
		}
		return nil, err
	}
	if flags.NArg() > 0 {
		return nil, fmt.Errorf("unexpected argument %q", flags.Arg(0))
	}
	if opts.rentals == "" || opts.requests == "" {
		return nil, errors.New("--rentals and --requests are required")
	}
	switch *format {
	case "table":
		opts.format = func(r *Report) (string, error) { return FormatTable(r), nil }
	case "json":
		opts.format = FormatJSON
	case "markdown":
		opts.format = func(r *Report) (string, error) { return FormatMarkdown(r), nil }
	default:
		return nil, fmt.Errorf("unknown format %q: use table, json or markdown", *format)
	}
	return opts, nil
}

func load(opts *options) (*Report, error) {
	var rentals []Rental
	var requests []Request
	err := withFile(opts.rentals, func(r io.Reader) (err error) {
		rentals, err = ReadRentals(r)
		return err
	})
	if err != nil {
		return nil, err
	}
	err = withFile(opts.requests, func(r io.Reader) (err error) {
		requests, err = ReadRequests(r)
		return err
	})
	if err != nil {
		return nil, err
	}
	report := Analyze(rentals, requests)
	if opts.prices == "" {
		return report, nil
	}
	err = withFile(opts.prices, func(r io.Reader) (err error) {
		report.BreakEven, err = BreakEven(report, r)
		return err
	})
	if err != nil {
		return nil, err
	}
	return report, nil
}

// withFile names the file in any error of read.
func withFile(path string, read func(io.Reader) error) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	if err := read(file); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

func warnTooIdle(report *Report, limit *big.Rat, stderr io.Writer) bool {
	found := false
	for _, rental := range report.Rentals {
		share := rental.IdleShare()
		if share.Cmp(limit) > 0 {
			found = true
			fmt.Fprintf(stderr, "rental %q was idle %s%% of its time, above %s%%\n", rental.Rental.ID, percentText(share), percentText(limit))
		}
	}
	return found
}

func percentText(share *big.Rat) string {
	return new(big.Rat).Mul(share, big.NewRat(100, 1)).FloatString(2)
}

// parsePercent reads a value such as 30% or 12.5% as a share from 0 to 1.
func parsePercent(text string) (*big.Rat, error) {
	digits, found := strings.CutSuffix(text, "%")
	if !found {
		return nil, errors.New("write it with a percent sign, such as 30%")
	}
	share, err := parseDecimal(digits)
	if err != nil {
		return nil, err
	}
	share.Quo(share, big.NewRat(100, 1))
	if share.Cmp(big.NewRat(1, 1)) > 0 {
		return nil, errors.New("must not be above 100%")
	}
	return share, nil
}
