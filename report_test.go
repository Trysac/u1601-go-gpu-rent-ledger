package gogpurentledger_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"strings"
	"testing"

	ledger "github.com/Trysac/u1601-go-gpu-rent-ledger"
)

const (
	rentalsFile  = "testdata/rentals.txt"
	requestsFile = "testdata/requests.txt"
	pricesFile   = "testdata/prices.txt"
)

func readFile(t *testing.T, path string) string {
	t.Helper()
	text, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(string(text), "\r\n", "\n")
}

// example is the report of the files in testdata, which the README also uses.
func example(t *testing.T) *ledger.Report {
	t.Helper()
	return analyze(t, readFile(t, rentalsFile), readFile(t, requestsFile))
}

func run(args ...string) (int, string, string) {
	var stdout, stderr bytes.Buffer
	code := ledger.Run(args, strings.NewReader(""), &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

type figures struct {
	ID         string  `json:"id"`
	Cost       string  `json:"cost"`
	Startup    string  `json:"startup_seconds"`
	Busy       string  `json:"busy_seconds"`
	Idle       string  `json:"idle_seconds"`
	Percent    string  `json:"idle_percent"`
	Requests   int     `json:"requests"`
	Output     string  `json:"output_tokens"`
	PerRequest *string `json:"cost_per_request"`
	PerMillion *string `json:"cost_per_million_output_tokens"`
}

func (f figures) cells(name string) []string {
	optional := func(text *string) string {
		if text == nil {
			return "n/a"
		}
		return *text
	}
	requests, _ := json.Marshal(f.Requests)
	return []string{name, f.Cost, f.Startup, f.Busy, f.Idle, f.Percent, string(requests), f.Output, optional(f.PerRequest), optional(f.PerMillion)}
}

func TestFormatsShowTheSameFigures(t *testing.T) {
	report := example(t)
	point, err := ledger.BreakEven(report, strings.NewReader(readFile(t, pricesFile)))
	if err != nil {
		t.Fatal(err)
	}
	report.BreakEven = point

	want := [][]string{
		{"gpu-a", "5.0000", "900.000", "3600.000", "2700.000", "37.50", "3", "1250000", "1.666667", "4.0000"},
		{"gpu-b", "0.6000", "1800.000", "0.000", "0.000", "0.00", "0", "0", "n/a", "n/a"},
		{"Total", "5.6000", "2700.000", "3600.000", "2700.000", "30.00", "3", "1250000", "1.866667", "4.4800"},
	}

	table := ledger.FormatTable(report)
	var tableRows [][]string
	for _, line := range strings.Split(table, "\n")[1:4] {
		tableRows = append(tableRows, strings.Fields(line))
	}
	markdown := ledger.FormatMarkdown(report)
	var markdownRows [][]string
	for _, line := range strings.Split(markdown, "\n")[2:5] {
		markdownRows = append(markdownRows, strings.Split(strings.Trim(line, "| "), " | "))
	}
	text, err := ledger.FormatJSON(report)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Rentals   []figures         `json:"rentals"`
		Total     figures           `json:"total"`
		Orphans   []map[string]any  `json:"orphans"`
		BreakEven map[string]string `json:"break_even"`
	}
	if err := json.Unmarshal([]byte(text), &doc); err != nil {
		t.Fatal(err)
	}
	var jsonRows [][]string
	for _, rental := range doc.Rentals {
		jsonRows = append(jsonRows, rental.cells(rental.ID))
	}
	jsonRows = append(jsonRows, doc.Total.cells("Total"))

	for name, got := range map[string][][]string{"table": tableRows, "markdown": markdownRows, "json": jsonRows} {
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s:\n got %q\nwant %q", name, got, want)
		}
	}

	orphan := "r4: 2026-01-02T09:00:00Z to 2026-01-02T09:01:00Z, 5000 output tokens\n"
	const sentence = "Renting is cheaper from 1120001 output tokens per rented hour (2.00 per million output tokens, example-provider, 2026-02-01).\n"
	for name, got := range map[string]string{"table": table, "markdown": markdown} {
		if !strings.Contains(got, "Requests outside every rental: 1\n") || !strings.Contains(got, orphan) || !strings.HasSuffix(got, sentence) {
			t.Errorf("%s misses the orphan or the break-even point:\n%s", name, got)
		}
	}
	if len(doc.Orphans) != 1 || doc.Orphans[0]["id"] != "r4" || doc.Orphans[0]["output_tokens"] != 5000.0 {
		t.Errorf("orphans = %v", doc.Orphans)
	}
	wantPoint := map[string]string{
		"output_tokens_per_rented_hour":   "1120001",
		"price_per_million_output_tokens": "2.00",
		"price_date":                      "2026-02-01",
		"price_source":                    "example-provider",
	}
	if !reflect.DeepEqual(doc.BreakEven, wantPoint) {
		t.Errorf("break_even = %v", doc.BreakEven)
	}
}

func TestEmptyJSONReportHasEmptyLists(t *testing.T) {
	text, err := ledger.FormatJSON(ledger.Analyze(nil, nil))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"rentals": []`, `"orphans": []`, `"break_even": null`} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %s in:\n%s", want, text)
		}
	}
	if !strings.HasSuffix(text, "}\n") {
		t.Error("the report must end with a line break")
	}
}

func TestIdsCannotChangeTheReport(t *testing.T) {
	line := rentalLine("ID", "2026-01-01T10:00:00Z", "2026-01-01T11:00:00Z", "1.125")
	report := analyze(t, strings.Replace(line, "ID", `a|b*\u001b[2J\n#`, 1), "")
	table := ledger.FormatTable(report)
	if strings.Contains(table, "\x1b") || !strings.Contains(table, "\na|b*\ufffd[2J\ufffd#  ") {
		t.Errorf("table:\n%q", table)
	}
	markdown := ledger.FormatMarkdown(report)
	if !strings.Contains(markdown, "| a\\|b\\*\ufffd\\[2J\ufffd\\# |") {
		t.Errorf("markdown:\n%q", markdown)
	}
	text, err := ledger.FormatJSON(report)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, `"hourly_price": "1.125"`) {
		t.Errorf("the price lost digits:\n%s", text)
	}
}

func TestRunExitCodes(t *testing.T) {
	files := []string{"--rentals", rentalsFile, "--requests", requestsFile}
	bad := filepath.Join(t.TempDir(), "bad.txt")
	if err := os.WriteFile(bad, []byte("\n{"), 0o600); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name   string
		args   []string
		code   int
		stderr string
	}{
		{"idle share is not checked by default", files, 0, ""},
		{"table", append(files[:4:4], "--format", "table"), 0, ""},
		{"json", append(files[:4:4], "--format", "json"), 0, ""},
		{"markdown", append(files[:4:4], "--format", "markdown", "--prices", pricesFile), 0, ""},
		{"exactly the limit", append(files[:4:4], "--max-idle", "37.5%"), 0, ""},
		{"above the limit", append(files[:4:4], "--max-idle", "30%"), 1, `rental "gpu-a" was idle 37.50% of its time, above 30.00%`},
		{"zero is a limit", append(files[:4:4], "--max-idle", "0%"), 1, "gpu-a"},
		{"no percent sign", append(files[:4:4], "--max-idle", "30"), 2, "percent sign"},
		{"fraction", append(files[:4:4], "--max-idle", "1/3%"), 2, "plain decimal"},
		{"above 100%", append(files[:4:4], "--max-idle", "100.1%"), 2, "above 100%"},
		{"unknown format", []string{"--rentals", "missing", "--requests", "missing", "--format", "csv"}, 2, `unknown format "csv"`},
		{"unknown option", []string{"--nope"}, 2, "nope"},
		{"extra argument", append(files[:4:4], "more"), 2, `unexpected argument "more"`},
		{"no files", nil, 2, "--rentals and --requests are required"},
		{"rentals missing", []string{"--rentals", "missing", "--requests", requestsFile}, 2, "missing"},
		{"bad rentals", []string{"--rentals", bad, "--requests", requestsFile}, 2, "bad.txt: line 2: "},
		{"bad requests", []string{"--rentals", rentalsFile, "--requests", bad}, 2, "bad.txt: line 2: "},
		{"bad prices", append(files[:4:4], "--prices", bad), 2, "bad.txt: line 2: "},
		{"help", []string{"--help"}, 0, "-max-idle SHARE"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			code, stdout, stderr := run(test.args...)
			if code != test.code || !strings.Contains(stderr, test.stderr) {
				t.Errorf("exit %d, stderr %q; want %d and %q", code, stderr, test.code, test.stderr)
			}
			if test.stderr == "" && stderr != "" {
				t.Errorf("unexpected stderr %q", stderr)
			}
			if printed := stdout != ""; printed != (test.code != 2 && test.name != "help") {
				t.Errorf("stdout = %q", stdout)
			}
		})
	}
}

type fullDisk struct{}

func (fullDisk) Write([]byte) (int, error) { return 0, errors.New("no space left") }

func TestRunReportsAFailedWrite(t *testing.T) {
	var stderr bytes.Buffer
	code := ledger.Run([]string{"--rentals", rentalsFile, "--requests", requestsFile}, strings.NewReader(""), fullDisk{}, &stderr)
	if code != 2 || !strings.Contains(stderr.String(), "no space left") {
		t.Errorf("exit %d, stderr %q", code, stderr.String())
	}
}

func TestExecutable(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "gpu-rent-ledger")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	if output, err := exec.Command("go", "build", "-o", binary, "./cmd/gpu-rent-ledger").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, output)
	}
	command := exec.Command(binary, "--rentals", rentalsFile, "--requests", requestsFile, "--max-idle", "30%")
	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	var exit *exec.ExitError
	if err := command.Run(); !errors.As(err, &exit) || exit.ExitCode() != 1 {
		t.Fatalf("got %v, want exit code 1", err)
	}
	if want := ledger.FormatTable(example(t)); stdout.String() != want {
		t.Errorf("stdout:\n%s\nwant:\n%s", stdout.String(), want)
	}
	if !strings.Contains(stderr.String(), "gpu-a") {
		t.Errorf("stderr = %q", stderr.String())
	}
}

// blocks returns the fenced blocks of the README in one language.
func blocks(t *testing.T, language string) []string {
	t.Helper()
	var found []string
	for _, match := range regexp.MustCompile("(?s)```"+language+"\n(.*?)```").FindAllStringSubmatch(readFile(t, "README.md"), -1) {
		found = append(found, match[1])
	}
	if len(found) == 0 {
		t.Fatalf("the README has no %s block", language)
	}
	return found
}

func TestReadmeCommandsPrintWhatTheReadmeShows(t *testing.T) {
	const prefix = "$ go run ./cmd/gpu-rent-ledger "
	for _, block := range blocks(t, "console") {
		command, want, _ := strings.Cut(block, "\n")
		if !strings.HasPrefix(command, prefix) {
			t.Fatalf("unexpected command %q", command)
		}
		code, stdout, stderr := run(strings.Fields(strings.TrimPrefix(command, prefix))...)
		if code != 0 || stdout != want {
			t.Errorf("%s\nexit %d, stderr %q\n got:\n%s\nwant:\n%s", command, code, stderr, stdout, want)
		}
	}
}

func TestReadmeProgramPrintsWhatTheReadmeShows(t *testing.T) {
	program := filepath.Join(t.TempDir(), "main.go")
	if err := os.WriteFile(program, []byte(blocks(t, "go")[0]), 0o600); err != nil {
		t.Fatal(err)
	}
	output, err := exec.Command("go", "run", program).CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, output)
	}
	if got, want := strings.ReplaceAll(string(output), "\r\n", "\n"), blocks(t, "text")[0]; got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestReadmeShowsTheExampleFiles(t *testing.T) {
	readme := readFile(t, "README.md")
	for _, path := range []string{rentalsFile, requestsFile, pricesFile} {
		first, _, _ := strings.Cut(readFile(t, path), "\n")
		if !strings.Contains(readme, first) {
			t.Errorf("the README does not show the first line of %s", path)
		}
	}
}
