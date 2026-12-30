package gogpurentledger

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/big"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"
	"unicode"
)

const notAvailable = "n/a"

// row holds the printed figures. Every format is written from it, so the three
// of them always show the same rounded values.
type row struct {
	Cost           string  `json:"cost"`
	Startup        string  `json:"startup_seconds"`
	Busy           string  `json:"busy_seconds"`
	Idle           string  `json:"idle_seconds"`
	IdlePercent    string  `json:"idle_percent"`
	Requests       int     `json:"requests"`
	OutputTokens   string  `json:"output_tokens"`
	CostPerRequest *string `json:"cost_per_request"`
	CostPerMillion *string `json:"cost_per_million_output_tokens"`
}

var headings = []string{
	"Rental", "Cost", "Start-up s", "Busy s", "Idle s", "Idle %",
	"Requests", "Output tokens", "Cost/request", "Cost/M output",
}

func newRow(f Figures) row {
	percent := f.IdleShare()
	percent.Mul(percent, big.NewRat(100, 1))
	return row{
		Cost:           f.Cost.FloatString(4),
		Startup:        f.StartupTime.FloatString(3),
		Busy:           f.BusyTime.FloatString(3),
		Idle:           f.IdleTime.FloatString(3),
		IdlePercent:    percent.FloatString(2),
		Requests:       f.Requests,
		OutputTokens:   f.OutputTokens.String(),
		CostPerRequest: optional(f.CostPerRequest, 6),
		CostPerMillion: optional(f.CostPerMillionOutputTokens, 4),
	}
}

func optional(value *big.Rat, decimals int) *string {
	if value == nil {
		return nil
	}
	text := value.FloatString(decimals)
	return &text
}

func (r row) cells(name string) []string {
	return []string{
		name, r.Cost, r.Startup, r.Busy, r.Idle, r.IdlePercent,
		strconv.Itoa(r.Requests), r.OutputTokens, orNotAvailable(r.CostPerRequest), orNotAvailable(r.CostPerMillion),
	}
}

func orNotAvailable(text *string) string {
	if text == nil {
		return notAvailable
	}
	return *text
}

// FormatTable writes the report as aligned text. Control characters in ids and
// sources are replaced, so an input file cannot drive the terminal.
func FormatTable(report *Report) string {
	var out bytes.Buffer
	table := tabwriter.NewWriter(&out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(table, strings.Join(headings, "\t"))
	for _, rental := range report.Rentals {
		fmt.Fprintln(table, strings.Join(newRow(rental.Figures).cells(printable(rental.Rental.ID)), "\t"))
	}
	fmt.Fprintln(table, strings.Join(newRow(report.Total).cells("Total"), "\t"))
	_ = table.Flush() // a bytes.Buffer never fails

	if len(report.Orphans) > 0 {
		fmt.Fprintf(&out, "\nRequests outside every rental: %d\n", len(report.Orphans))
		for _, orphan := range report.Orphans {
			fmt.Fprintf(&out, "  %s\n", orphanText(orphan, printable))
		}
	}
	if report.BreakEven != nil {
		fmt.Fprintf(&out, "\n%s\n", breakEvenText(report.BreakEven, printable))
	}
	return out.String()
}

// FormatMarkdown writes the report as Markdown. Characters of ids and sources
// that Markdown would interpret are escaped.
func FormatMarkdown(report *Report) string {
	var out strings.Builder
	line := func(cells []string) {
		fmt.Fprintf(&out, "| %s |\n", strings.Join(cells, " | "))
	}
	line(headings)
	fmt.Fprintf(&out, "| --- |%s\n", strings.Repeat(" ---: |", len(headings)-1))
	for _, rental := range report.Rentals {
		line(newRow(rental.Figures).cells(escapeMarkdown(rental.Rental.ID)))
	}
	line(newRow(report.Total).cells("Total"))

	if len(report.Orphans) > 0 {
		fmt.Fprintf(&out, "\nRequests outside every rental: %d\n\n", len(report.Orphans))
		for _, orphan := range report.Orphans {
			fmt.Fprintf(&out, "- %s\n", orphanText(orphan, escapeMarkdown))
		}
	}
	if report.BreakEven != nil {
		fmt.Fprintf(&out, "\n%s\n", breakEvenText(report.BreakEven, escapeMarkdown))
	}
	return out.String()
}

type jsonRental struct {
	ID          string `json:"id"`
	Start       string `json:"start"`
	End         string `json:"end"`
	HourlyPrice string `json:"hourly_price"`
	row
}

type jsonOrphan struct {
	ID           string `json:"id"`
	Start        string `json:"start"`
	End          string `json:"end"`
	OutputTokens int64  `json:"output_tokens"`
}

type jsonBreakEven struct {
	TokensPerHour string `json:"output_tokens_per_rented_hour"`
	Price         string `json:"price_per_million_output_tokens"`
	Date          string `json:"price_date"`
	Source        string `json:"price_source"`
}

type jsonReport struct {
	Rentals   []jsonRental   `json:"rentals"`
	Total     row            `json:"total"`
	Orphans   []jsonOrphan   `json:"orphans"`
	BreakEven *jsonBreakEven `json:"break_even"`
}

// FormatJSON writes the report as indented JSON. Decimal figures are strings,
// so no reader turns them into floating point by accident; a figure that is not
// available is null.
func FormatJSON(report *Report) (string, error) {
	doc := jsonReport{Rentals: []jsonRental{}, Orphans: []jsonOrphan{}, Total: newRow(report.Total)}
	for _, rental := range report.Rentals {
		doc.Rentals = append(doc.Rentals, jsonRental{
			ID:          rental.Rental.ID,
			Start:       rental.Rental.Start.Format(time.RFC3339Nano),
			End:         rental.Rental.End.Format(time.RFC3339Nano),
			HourlyPrice: priceText(rental.Rental.HourlyPrice),
			row:         newRow(rental.Figures),
		})
	}
	for _, orphan := range report.Orphans {
		doc.Orphans = append(doc.Orphans, jsonOrphan{
			ID:           orphan.ID,
			Start:        orphan.Start.Format(time.RFC3339Nano),
			End:          orphan.End.Format(time.RFC3339Nano),
			OutputTokens: orphan.OutputTokens,
		})
	}
	if point := report.BreakEven; point != nil {
		doc.BreakEven = &jsonBreakEven{
			TokensPerHour: point.TokensPerHour.String(),
			Price:         priceText(point.Price.Price),
			Date:          point.Price.Date.Format(time.DateOnly),
			Source:        point.Price.Source,
		}
	}
	text, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return "", err
	}
	return string(text) + "\n", nil
}

func orphanText(orphan Request, clean func(string) string) string {
	return fmt.Sprintf("%s: %s to %s, %d output tokens", clean(orphan.ID),
		orphan.Start.Format(time.RFC3339Nano), orphan.End.Format(time.RFC3339Nano), orphan.OutputTokens)
}

func breakEvenText(point *BreakEvenPoint, clean func(string) string) string {
	return fmt.Sprintf("Renting is cheaper from %s output tokens per rented hour (%s per million output tokens, %s, %s).",
		point.TokensPerHour, priceText(point.Price.Price), clean(point.Price.Source), point.Price.Date.Format(time.DateOnly))
}

// priceText keeps every digit of a price that was read from a decimal and shows
// at least two decimals.
func priceText(price *big.Rat) string {
	decimals, _ := price.FloatPrec()
	return price.FloatString(max(decimals, 2))
}

func printable(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return unicode.ReplacementChar
	}, text)
}

func escapeMarkdown(text string) string {
	var out strings.Builder
	for _, r := range printable(text) {
		if strings.ContainsRune("\\`*_[]<>|&~#$", r) {
			out.WriteByte('\\')
		}
		out.WriteRune(r)
	}
	return out.String()
}
