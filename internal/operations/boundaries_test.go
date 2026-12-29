package operations

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/petergi/ebook-mechanic-lib/pkg/ebmlib"
)

func TestReadOnlyInventory(t *testing.T) {
	dir := t.TempDir()
	for folder, files := range map[string][]string{
		"author/full":  {"book.EPUB", "COVER.JPG", "metadata.opf"},
		"author/empty": nil, "author/missing": {"metadata.opf"}, "author/bare": {"novel.azw3"},
		"author/unknown": {"notes.dat"}, "author/nested/more": nil,
		"author/.hidden": {"hidden.pdf"}, "empty": nil, ".ebm": nil} {
		path := filepath.Join(dir, folder)
		if e := os.MkdirAll(path, 0700); e != nil {
			t.Fatal(e)
		}
		for _, f := range files {
			if e := os.WriteFile(filepath.Join(path, f), []byte(f), 0600); e != nil {
				t.Fatal(e)
			}
		}
	}
	count := 0
	r := ScanCalibre(t.Context(), dir, func(i, n int, name string) {
		count++
		if count != i || n != 2 || name == "" {
			t.Error(i, n, name)
		}
	})
	if count != 2 || len(r.Authors) != 2 || r.TotalBooks != 6 || len(r.Warnings) != 2 || len(r.EmptyBooks) != 1 || len(r.EmptyAuthors) != 1 || len(r.BooksWithoutFiles) != 1 || len(r.BooksWithoutMeta) != 1 || r.BooksWithoutMeta[0].BookTitle != "bare" || !r.BooksWithoutFiles[0].HasOPF {
		t.Fatalf("%+v", r)
	}
	file := filepath.Join(dir, "author", "full", "book.EPUB")
	if b, e := os.ReadFile(file); e != nil || string(b) != "book.EPUB" {
		t.Fatal(e)
	}
	for _, bad := range []string{file, filepath.Join(dir, "absent")} {
		if got := ScanCalibre(t.Context(), bad, nil); len(got.Warnings) != 1 || got.TotalAuthors != 0 {
			t.Fatal(got)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	stopped := ScanCalibre(ctx, dir, func(int, int, string) { cancel() })
	if len(stopped.Warnings) != 1 || stopped.TotalBooks != 0 {
		t.Fatal(stopped)
	}
	gone := ScanCalibre(t.Context(), dir, func(_, _ int, name string) {
		if name == "author" {
			if e := os.Rename(filepath.Join(dir, name), filepath.Join(dir, "moved")); e != nil {
				t.Fatal(e)
			}
		}
	})
	if len(gone.Warnings) != 1 || gone.TotalBooks != 0 {
		t.Fatal(gone)
	}
}

func TestDiscoveryAndInputLimits(t *testing.T) {
	for _, opts := range []FindFilesOptions{{MaxDepth: -2}, {Extensions: []string{"mobi"}}} {
		if _, err := Discover(t.Context(), "testdata", opts); err == nil {
			t.Fatal(opts)
		}
	}
	dir := t.TempDir()
	legacy := filepath.Join(dir, "copy_original.pdf")
	if e := os.WriteFile(legacy, nil, 0600); e != nil {
		t.Fatal(e)
	}
	var warned string
	got, err := Discover(t.Context(), dir, FindFilesOptions{MaxDepth: -1, Repair: true, Warn: func(p string) { warned = p }})
	if err != nil || len(got) != 0 || warned != legacy {
		t.Fatal(got, err, warned)
	}
	if e := os.Truncate(legacy, MaxBookBytes+1); e != nil {
		t.Fatal(e)
	}
	if _, e := NewValidateOperation(t.Context()).Execute(legacy); e == nil || !strings.Contains(e.Error(), "regular book") {
		t.Fatal(e)
	}
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	if _, e := z.Create("entry"); e != nil {
		t.Fatal(e)
	}
	if e := z.Close(); e != nil {
		t.Fatal(e)
	}
	data := buf.Bytes()
	start := bytes.Index(data, []byte("PK\x01\x02"))
	if start < 0 {
		t.Fatal("no central directory")
	}
	binary.LittleEndian.PutUint32(data[start+24:], 64<<20+1)
	path := filepath.Join(dir, "too-large.epub")
	if e := os.WriteFile(path, data, 0600); e != nil {
		t.Fatal(e)
	}
	if _, e := NewValidateOperation(t.Context()).Execute(path); e == nil || !strings.Contains(e.Error(), "decoded size") {
		t.Fatal(e)
	}
}
func TestBatchEdgesAndSerialization(t *testing.T) {
	if (Result{}).outcome() != "failed" {
		t.Fatal("empty result accepted")
	}
	for _, r := range []Result{{Error: os.ErrInvalid}, {Report: &ebmlib.ValidationReport{IsValid: true}}} {
		data, e := json.Marshal(r)
		if e != nil {
			t.Fatal(e)
		}
		var got struct{ Error *string }
		if e = json.Unmarshal(data, &got); e != nil || (got.Error == nil) != (r.Error == nil) || r.Error != nil && *got.Error != r.Error.Error() {
			t.Fatal(string(data), e)
		}
	}
	cfg := DefaultBatchConfig()
	cfg.SummaryOnly = true
	if rows := NewBatchProcessor(t.Context(), cfg).Execute(nil, OperationRepair); len(rows) != 0 {
		t.Fatal(rows)
	}
	bp := NewBatchProcessor(t.Context(), cfg)
	bp.Cancel()
	if e := bp.processTask(Task{}).Error; !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
	cfg.RepairMode = RepairSaveModeNoBackup
	bp = NewBatchProcessor(t.Context(), cfg)
	defer bp.Cancel()
	if e := bp.processTask(Task{FilePath: "testdata/minimal.epub", Operation: OperationRepair}).Error; e == nil || !strings.Contains(e.Error(), "required") {
		t.Fatal(e)
	}
	row := NewBatchProcessor(t.Context(), cfg).Execute([]string{"testdata/missing_title.epub"}, OperationValidate)[0]
	if row.Report == nil || len(row.Report.Errors) != 0 || row.Status != "invalid" {
		t.Fatalf("%+v", row)
	}
}
func TestStubPlanRequiresExactAutomatedMatches(t *testing.T) {
	a := ebmlib.RepairAction{Type: "create_xhtml_stub", Target: "chapter", Automated: true}
	other := a
	other.Description = "different scope"
	manual := a
	manual.Automated = false
	got := uniqueStubs([]ebmlib.RepairAction{a, a, other, manual})
	if len(got) != 3 || got[1].Description != other.Description || got[2].Automated {
		t.Fatal(got)
	}
	if complete(&ebmlib.RepairPreview{Actions: got}, &ebmlib.RepairResult{Success: true, ActionsApplied: got}) {
		t.Fatal("manual action counted")
	}
}

func TestCompactRepairKeepsRecoveryState(t *testing.T) {
	r := Result{Repair: &ebmlib.RepairResult{Success: true, BackupPath: "copy", Report: &ebmlib.ValidationReport{}, ActionsApplied: []ebmlib.RepairAction{{Automated: true}}}}
	r.discardDetails()
	if r.outcome() != "repaired" || r.Repair.Report != nil || r.Repair.ActionsApplied != nil || r.Repair.BackupPath != "copy" {
		t.Fatal(r)
	}
}

func TestCancellationWhileDeliveringDetails(t *testing.T) {
	cfg := DefaultBatchConfig()
	cfg.NumWorkers = 1
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	cfg.StoreDetail = func(Result) error { cancel(); return nil }
	rows := NewBatchProcessor(ctx, cfg).Execute([]string{"testdata/minimal.epub", "testdata/no_eof.pdf"}, OperationValidate)
	if rows[0].Status != "valid" || rows[1].Status != "cancelled" {
		t.Fatal(rows)
	}
}

func TestInaccessibleInventory(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root bypasses directory permissions")
	}
	root := t.TempDir()
	child := filepath.Join(root, "author", "book")
	if e := os.MkdirAll(child, 0700); e != nil {
		t.Fatal(e)
	}
	for _, d := range []string{child, root} {
		if e := os.Chmod(d, 0000); e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() {
			if e := os.Chmod(d, 0700); e != nil {
				t.Error(e)
			}
		})
		if _, e := os.ReadDir(d); e == nil {
			t.Skip("directory permissions not enforced")
		}
		if r := ScanCalibre(t.Context(), root, nil); len(r.Warnings) == 0 || r.TotalBooks != 0 {
			t.Fatal(r)
		}
		if _, err := Discover(t.Context(), root, FindFilesOptions{Recursive: true, MaxDepth: -1}); err == nil {
			t.Fatal("partial discovery")
		}
	}
}
