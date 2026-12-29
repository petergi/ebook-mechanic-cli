package operations

import (
	"archive/zip"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/petergi/ebook-mechanic-lib/pkg/ebmlib"
)

const MaxBookBytes = 256 << 20

// ValidateOperation handles ebook validation
type ValidateOperation struct {
	ctx context.Context
}

// NewValidateOperation creates a new validation operation
func NewValidateOperation(ctx context.Context) *ValidateOperation {
	return &ValidateOperation{ctx: ctx}
}

// Execute performs validation on the given file
func (v *ValidateOperation) Execute(filePath string) (*ebmlib.ValidationReport, error) {
	ext, err := repairExtension(filePath)
	if err != nil {
		return nil, err
	}
	if err = v.ctx.Err(); err != nil {
		return nil, err
	}
	info, err := os.Lstat(filePath)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > MaxBookBytes {
		return nil, fmt.Errorf("expected regular book up to %d bytes", MaxBookBytes)
	}
	if ext == ".epub" {
		z, e := zip.OpenReader(filePath)
		if e == nil {
			var n uint64
			for _, f := range z.File {
				if f.UncompressedSize64 > 64<<20 || f.UncompressedSize64 > (512<<20)-n {
					_ = z.Close()
					return nil, fmt.Errorf("EPUB exceeds decoded size limit")
				}
				n += f.UncompressedSize64
			}
			if e = z.Close(); e != nil {
				return nil, e
			}
		}
	}
	switch ext {
	case ".epub":
		return ebmlib.ValidateEPUBWithContext(v.ctx, filePath)
	case ".pdf":
		return ebmlib.ValidatePDFWithContext(v.ctx, filePath)
	default:
		return nil, fmt.Errorf("unsupported file type: %s (expected .epub or .pdf)", ext)
	}
}

// ValidateResult contains the result of a validation operation
type ValidateResult struct {
	FilePath string
	Report   *ebmlib.ValidationReport
	Error    error
}

// Reserve the full decoded ceiling for EPUB, and allow for multiple PDF buffers.
// This bounds estimated concurrent input work, not allocator or library overhead.
const batchBudget int64 = 1 << 30

func estimateMemory(name string) int64 {
	if strings.EqualFold(filepath.Ext(name), ".epub") {
		return 512 << 20
	}
	st, err := os.Lstat(name)
	if err != nil || st.Size() > MaxBookBytes {
		return batchBudget
	}
	return min(batchBudget, max(32<<20, 6*st.Size()))
}
