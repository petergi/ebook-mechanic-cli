package operations

import (
	"errors"
	"io"
	"testing"
)

func TestDetailFailureStopsAdmission(t *testing.T) {
	cfg := DefaultBatchConfig()
	cfg.NumWorkers = 1
	calls := 0
	cfg.StoreDetail = func(r Result) error {
		calls++
		if r.Report == nil || r.Status != "valid" {
			t.Errorf("missing details: %+v", r)
		}
		return io.ErrShortWrite
	}
	bp := NewBatchProcessor(t.Context(), cfg)
	rows := bp.Execute([]string{"testdata/minimal.epub", "testdata/missing_title.epub", "testdata/no_eof.pdf"}, OperationValidate)
	br := AggregateResults(rows, 0, OperationValidate)
	if calls != 1 || !errors.Is(bp.ReportError(), io.ErrShortWrite) || br.Counts["valid"] != 1 || br.Counts["skipped"] != 2 || br.Total != 3 {
		t.Fatal(calls, bp.ReportError(), br.Counts)
	}
}
