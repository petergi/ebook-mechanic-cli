//go:build !darwin

package operations

import (
	"os"
	"path/filepath"
	"testing"
)

func TestUnsupportedRepairWorker(t *testing.T) {
	path := filepath.Join(t.TempDir(), "book.pdf")
	if e := os.WriteFile(path, []byte("preserve"), 0600); e != nil {
		t.Fatal(e)
	}
	bp := NewBatchProcessor(t.Context(), DefaultBatchConfig())
	defer bp.Cancel()
	if r := bp.processTask(Task{FilePath: path, Operation: OperationRepair}); r.Error == nil || r.Repair != nil {
		t.Fatal(r)
	}
	if b, e := os.ReadFile(path); e != nil || string(b) != "preserve" {
		t.Fatal(e)
	}
}
