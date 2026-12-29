package cli

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/petergi/ebook-mechanic-cli/internal/operations"
	"github.com/petergi/ebook-mechanic-lib/pkg/ebmlib"
)

const sampleBook = "../operations/testdata/minimal.epub"

func TestEntryAndOptionErrors(t *testing.T) {
	old := os.Args
	defer func() { os.Args = old }()
	for _, test := range []struct {
		args []string
		want string
	}{
		{[]string{}, ""}, {[]string{sampleBook, "--verbose"}, ""},
		{[]string{"unknown.book"}, "unknown command or file"},
		{[]string{"validate", "-"}, "--type is required"},
		{[]string{"validate", "-", "--type", "rtf"}, "invalid file type"},
		{[]string{"validate", sampleBook, "--format", "bad"}, "invalid report options"},
		{[]string{"validate", sampleBook, "--min-severity", "bad"}, "invalid severity"},
		{[]string{"validate", sampleBook, "--severity", "bad"}, "invalid severity"},
		{[]string{"validate", sampleBook, "--max-errors", "-1"}, "negative"},
		{[]string{"validate", sampleBook, "-o", sampleBook}, "failed to write report"},
		{[]string{"repair", sampleBook, "--format", "bad"}, "invalid report options"},
		{[]string{"repair", sampleBook, "-o", sampleBook}, "choose a new"},
		{[]string{"repair", "absent.pdf", "--verbose", "--aggressive"}, "repair failed"},
		{[]string{"batch", "validate", "../operations/testdata", "--json-version", "2"}, "choose"},
		{[]string{"batch", "validate", "../operations/testdata", "--json-version", "3"}, "choose"},
		{[]string{"batch", "validate", "../operations/testdata", "-o", sampleBook}, "choose a new"},
		{[]string{"batch", "validate", "../operations/testdata", "--progress", "simple", "--verbose"}, "one or more books"},
	} {
		os.Args = append([]string{"ebm"}, test.args...)
		err := Execute()
		if (err == nil) != (test.want == "") || err != nil && !strings.Contains(err.Error(), test.want) {
			t.Errorf("%v: %v, expected %q", test.args, err, test.want)
		}
	}
}
func TestStdinFailures(t *testing.T) {
	old := os.Stdin
	defer func() { os.Stdin = old }()
	f, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	os.Stdin = f
	if _, e := validateFromStdin(t.Context(), "PDF"); e == nil || !strings.Contains(e.Error(), "stdin must contain") {
		t.Fatal(e)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, e := validateFromStdin(ctx, "pdf"); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
	invalid := filepath.Join(t.TempDir(), "missing")
	for _, key := range []string{"TMPDIR", "TEMP", "TMP"} {
		t.Setenv(key, invalid)
	}
	if _, e := validateFromStdin(t.Context(), "pdf"); !errors.Is(e, os.ErrNotExist) {
		t.Fatal(e)
	}
}

func TestBatchSafetyAndProgress(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "old_original.pdf")
	if e := os.WriteFile(p, []byte("unchanged"), 0600); e != nil {
		t.Fatal(e)
	}
	flags := defaultBatchFlags(true)
	flags.aggressive = true
	root := &RootFlags{Format: "json"}
	if err := runBatchRepair(t.Context(), dir, flags, root); err == nil || !strings.Contains(err.Error(), "no matching") {
		t.Fatal(err)
	}
	flags.noBackup = true
	if e := runBatchRepair(t.Context(), dir, flags, root); e == nil || !strings.Contains(e.Error(), "requires backup") {
		t.Fatal(e)
	}
	if data, e := os.ReadFile(p); e != nil || string(data) != "unchanged" {
		t.Fatal(e)
	}
	// A character device exercises automatic progress without using a user's terminal.
	sink, e := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if e != nil {
		t.Fatal(e)
	}
	old := os.Stderr
	os.Stderr = sink
	defer func() { os.Stderr = old; _ = sink.Close() }()
	if e = runBatchValidate(t.Context(), dir, defaultBatchFlags(false), root); !errors.Is(e, errUnsuccessful) {
		t.Fatal(e)
	}
}

func TestDetailedReports(t *testing.T) {
	issue := ebmlib.ValidationError{Code: "CODE", Message: "issue", Location: &ebmlib.ErrorLocation{File: "part", Line: 3}}
	issues := []ebmlib.ValidationError{issue}
	v := &ebmlib.ValidationReport{FilePath: "book", Errors: issues, Warnings: issues, Info: issues}
	valid := &ebmlib.ValidationReport{FilePath: "good", IsValid: true}
	bad := &ebmlib.RepairResult{Error: errors.New("incomplete"), Report: v, BackupPath: "saved"}
	fixed := &ebmlib.RepairResult{Success: true, ActionsApplied: []ebmlib.RepairAction{{Description: "restored"}}, Report: valid}
	batch := operations.AggregateResults([]operations.Result{{FilePath: "a", Repair: bad}, {FilePath: "b", Repair: fixed}, {FilePath: "c", Error: context.Canceled}, {FilePath: "d", Error: io.ErrShortWrite}, {FilePath: "e", Repair: &ebmlib.RepairResult{Success: true}}}, 0, operations.OperationRepair)
	for _, format := range []OutputFormat{FormatMarkdown, FormatText, FormatJSON} {
		f := NewFormatter(format, true)
		check := func(output string, err error, want ...string) {
			t.Helper()
			if err != nil || format == FormatJSON && !json.Valid([]byte(output)) {
				t.Fatal(output, err)
			}
			for _, s := range want {
				if !strings.Contains(output, s) {
					t.Errorf("format %v missing %q in %s", format, s, output)
				}
			}
		}
		s, e := f.FormatValidation(v)
		check(s, e, "issue", "part")
		if format != FormatJSON && !strings.Contains(s, "part:3") {
			t.Error(s)
		}
		s, e = f.FormatValidation(valid)
		check(s, e, "good")
		s, e = f.FormatRepair(bad, v)
		check(s, e, "incomplete", "saved")
		s, e = f.FormatRepair(fixed, valid)
		check(s, e, "restored")
		s, e = f.FormatBatchRepair(&batch, false)
		check(s, e, "saved", "short write")
		s, e = f.FormatBatchValidation(&batch, false)
		check(s, e, "short write")
	}
	opts, e := NewReportOptions(&RootFlags{Format: "json", Severities: []string{"warning"}, Output: filepath.Join(t.TempDir(), "report.json")})
	if e != nil {
		t.Fatal(e)
	}
	opts.Version = 2
	if e = WriteBatchRepairReport(&batch, opts); e != nil {
		t.Fatal(e)
	}
	raw, e := os.ReadFile(opts.OutputPath)
	if e != nil {
		t.Fatal(e)
	}
	var got struct{ Files []fileV2 }
	if e = json.Unmarshal(raw, &got); e != nil || len(got.Files) != 5 {
		t.Fatal(string(raw), e)
	}
	r := got.Files[0]
	if r.Backup != "saved" || *r.Issues != 3 || *r.Displayed != 1 || len(r.Validation.Warnings) != 1 || len(got.Files[1].Actions) != 1 {
		t.Fatal(string(raw))
	}
	if err := WriteBatchRepairReport(&batch, opts); !errors.Is(err, os.ErrExist) {
		t.Fatal(err)
	}
}
func TestReportEncodingAndFinalizationErrors(t *testing.T) {
	v := &ebmlib.ValidationReport{Metadata: map[string]any{"bad": make(chan int)}}
	b := operations.AggregateResults([]operations.Result{{Report: v}}, 0, operations.OperationValidate)
	opts, e := NewReportOptions(&RootFlags{Format: "json", Output: filepath.Join(t.TempDir(), "new.json")})
	if e != nil {
		t.Fatal(e)
	}
	for _, err := range []error{WriteReport(v, opts), WriteRepairReport(&ebmlib.RepairResult{}, v, opts), WriteBatchValidationReport(&b, opts), WriteBatchRepairReport(&b, opts)} {
		var unsupported *json.UnsupportedTypeError
		if !errors.As(err, &unsupported) {
			t.Fatalf("encoding result: %v", err)
		}
	}
	if _, e = os.Stat(opts.OutputPath); !errors.Is(e, os.ErrNotExist) {
		t.Fatal("saved unencodable JSON")
	}
	opts.Version = 2
	if e = WriteBatchValidationReport(&b, opts); e == nil {
		t.Fatal("v2 encoding failure lost")
	}
	opts.OutputPath += ".json"
	if e = opts.reserve(); e != nil {
		t.Fatal(e)
	}
	opts.close()
	if opts.destination != nil {
		t.Fatal("reserved handle not released")
	}
	opts.OutputPath += ".json"
	if e = opts.reserve(); e != nil {
		t.Fatal(e)
	}
	if e = opts.destination.Close(); e != nil {
		t.Fatal(e)
	}
	if e = WriteBatchValidationReport(&b, opts); e == nil {
		t.Fatal("closed output accepted")
	}
}
