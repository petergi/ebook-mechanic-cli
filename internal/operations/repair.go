package operations

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"

	"github.com/petergi/ebook-mechanic-lib/pkg/ebmlib"
)

// RepairOperation handles ebook repair
type RepairOperation struct {
	ctx        context.Context
	expected   os.FileInfo
	aggressive bool
}

// RepairSaveMode controls how repaired files are saved.
type RepairSaveMode string

const (
	RepairSaveModeBackupOriginal RepairSaveMode = "backup-original"
	RepairSaveModeNoBackup       RepairSaveMode = "no-backup"
)

// NewRepairOperation creates a new repair operation
func NewRepairOperation(ctx context.Context) *RepairOperation {
	return &RepairOperation{ctx: ctx}
}

// WithAggressive enables aggressive repair mode for the operation.
func (r *RepairOperation) WithAggressive(enabled bool) *RepairOperation {
	r.aggressive = enabled
	return r
}

// Preview generates a repair preview for the given file
func (r *RepairOperation) Preview(filePath string) (*ebmlib.RepairPreview, error) {
	ext := strings.ToLower(filepath.Ext(filePath))

	switch ext {
	case ".epub":
		return ebmlib.PreviewEPUBRepairWithOptions(r.ctx, filePath, ebmlib.RepairOptions{Aggressive: r.aggressive})
	case ".pdf":
		return ebmlib.PreviewPDFRepairWithContext(r.ctx, filePath)
	default:
		return nil, fmt.Errorf("unsupported file type: %s (expected .epub or .pdf)", ext)
	}
}

// Execute performs repair on the given file
func (r *RepairOperation) Execute(filePath string) (*ebmlib.RepairResult, error) {
	result, _, err := r.ExecuteWithSaveMode(filePath, RepairSaveModeBackupOriginal, "")
	return result, err
}

// ExecuteWithPreview performs repair using a pre-generated preview
func (r *RepairOperation) ExecuteWithPreview(filePath string, preview *ebmlib.RepairPreview, outputPath string) (*ebmlib.RepairResult, error) {
	if _, err := repairExtension(filePath); err != nil {
		return nil, err
	}
	return nil, fmt.Errorf("direct repair output is disabled")
}

// checkedWriter is available in the local library and the next release.
// Do not fall back to the path-based API that can hide finalization errors.
type checkedWriter interface {
	RepairTo(context.Context, string, io.ReaderAt, int64, *ebmlib.RepairPreview, io.Writer) (*ebmlib.RepairResult, error)
}

func (r *RepairOperation) ExecuteWithSaveMode(filePath string, mode RepairSaveMode, backupDir string) (*ebmlib.RepairResult, string, error) {
	ext, err := repairExtension(filePath)
	if err != nil {
		return nil, "", err
	}
	if err = r.ctx.Err(); err != nil {
		return nil, "", err
	}
	if mode != RepairSaveModeBackupOriginal {
		return nil, "", fmt.Errorf("verified backup and validation required")
	}
	writer, ok := any(ebmlib.RepairOptions{Aggressive: r.aggressive}).(checkedWriter)
	if !ok {
		return nil, "", fmt.Errorf("repair disabled: this build needs ebook-mechanic-lib with checked RepairTo support")
	}
	result, err := r.publish(filePath, ext, backupDir, writer)
	if err != nil || result == nil || !result.Success {
		return result, "", err
	}
	return result, filePath, nil
}

func complete(p *ebmlib.RepairPreview, result *ebmlib.RepairResult) bool {
	if result == nil || !result.Success || result.Error != nil || len(p.Actions) == 0 || len(p.Actions) != len(result.ActionsApplied) {
		return false
	}
	counts := make(map[[2]string]int)
	for _, a := range p.Actions {
		if !a.Automated {
			return false
		}
		counts[[2]string{a.Type, a.Target}]++
	}
	for _, a := range result.ActionsApplied {
		k := [2]string{a.Type, a.Target}
		counts[k]--
		if counts[k] < 0 || !a.Automated {
			return false
		}
	}
	return true
}

// RepairResult contains the result of a repair operation
type RepairResult struct {
	FilePath string
	Result   *ebmlib.RepairResult
	Error    error
}

func repairExtension(filePath string) (string, error) {
	ext := strings.ToLower(filepath.Ext(filePath))
	switch ext {
	case ".epub", ".pdf":
		return ext, nil
	default:
		return ext, fmt.Errorf("unsupported file type: %s (expected .epub or .pdf)", ext)
	}
}

// The EPUB adapter schedules one stub per missing member, even when the
// manifest and spine both reference it. Collapse only identical stub requests.
func uniqueStubs(actions []ebmlib.RepairAction) []ebmlib.RepairAction {
	seen := make(map[string]ebmlib.RepairAction)
	out := make([]ebmlib.RepairAction, 0, len(actions))
	for _, a := range actions {
		if a.Type == "create_xhtml_stub" {
			if first, ok := seen[a.Target]; ok && reflect.DeepEqual(a, first) {
				continue
			}
			seen[a.Target] = a
		}
		out = append(out, a)
	}
	return out
}
