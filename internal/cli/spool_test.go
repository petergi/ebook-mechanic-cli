package cli

import (
	"encoding/json"
	"errors"
	"github.com/petergi/ebook-mechanic-cli/internal/operations"
	"github.com/petergi/ebook-mechanic-lib/pkg/ebmlib"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestDetailedReportSpool(t *testing.T) {
	opts, err := NewReportOptions(&RootFlags{Format: "json", Output: filepath.Join(t.TempDir(), "batch.json"), MaxErrors: 1})
	if err != nil {
		t.Fatal(err)
	}
	if err = opts.startSpool(); err != nil {
		t.Fatal(err)
	}
	s := opts.spool
	defer func() {
		if e := s.close(); e != nil {
			t.Error(e)
		}
		if _, e := os.Stat(s.file.Name()); !errors.Is(e, os.ErrNotExist) {
			t.Error("temporary data retained")
		}
	}()
	st, e := s.file.Stat()
	if e != nil || runtime.GOOS != "windows" && st.Mode().Perm()&0077 != 0 {
		t.Fatal("spool not private", e)
	}
	bad := operations.Result{FilePath: "z", Status: "invalid", Report: &ebmlib.ValidationReport{Errors: []ebmlib.ValidationError{{Code: "first"}, {Code: "hidden"}}}}
	good := operations.Result{FilePath: "a", Status: "valid", Report: &ebmlib.ValidationReport{IsValid: true}}
	for _, r := range []operations.Result{bad, good} {
		if e = opts.storeRow(r); e != nil {
			t.Fatal(e)
		}
	}
	bad.Report.Errors = nil
	b := operations.AggregateResults([]operations.Result{bad, good, {FilePath: "b", Error: os.ErrInvalid}}, 0, operations.OperationValidate)
	if e = opts.writeV2(&b); e != nil {
		t.Fatal(e)
	}
	data, e := os.ReadFile(opts.OutputPath)
	if e != nil {
		t.Fatal(e)
	}
	var got struct{ Files []fileV2 }
	if e = json.Unmarshal(data, &got); e != nil || len(got.Files) != 3 {
		t.Fatal(string(data), e)
	}
	rows := got.Files
	if rows[0].Path != "a" || rows[1].Error == "" || rows[2].Path != "z" || *rows[2].Issues != 2 || *rows[2].Displayed != 1 || rows[2].Validation.Errors[0].Code != "first" {
		t.Fatal(string(data))
	}
	if e = s.file.Truncate(0); e != nil {
		t.Fatal(e)
	}
	opts.OutputPath += ".json"
	if err = opts.writeV2(&b); err == nil {
		t.Fatal("truncated spool accepted")
	}
}

func TestStagingFailure(t *testing.T) {
	opts, err := NewReportOptions(&RootFlags{Format: "json"})
	if err != nil {
		t.Fatal(err)
	}
	if err = opts.startSpool(); err != nil {
		t.Fatal(err)
	}
	if err = opts.storeRow(operations.Result{Report: &ebmlib.ValidationReport{Metadata: map[string]any{"bad": make(chan int)}}}); err == nil {
		t.Fatal("unencodable record accepted")
	}
	if err = opts.spool.close(); err != nil {
		t.Fatal(err)
	}
	if err = opts.storeRow(operations.Result{}); err == nil {
		t.Fatal("closed spool accepted")
	}
	dir := t.TempDir()
	for _, key := range []string{"TMPDIR", "TEMP", "TMP"} {
		t.Setenv(key, filepath.Join(dir, "absent"))
	}
	cfg := defaultBatchFlags(false)
	cfg.jsonVersion = 2
	root := &RootFlags{Format: "json", Output: filepath.Join(dir, "output.json")}
	if err = runBatchValidate(t.Context(), "../operations/testdata", cfg, root); !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	if _, e := os.Stat(root.Output); !errors.Is(e, os.ErrNotExist) {
		t.Fatal(e)
	}
	cfg.summaryOnly = true
	if err = runBatchValidate(t.Context(), "../operations/testdata", cfg, root); !errors.Is(err, errUnsuccessful) {
		t.Fatal(err)
	}
	if data, e := os.ReadFile(root.Output); e != nil || !json.Valid(data) {
		t.Fatal(e)
	}
}
