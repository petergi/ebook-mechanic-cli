package cli

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"sort"

	"github.com/petergi/ebook-mechanic-cli/internal/operations"
	"github.com/petergi/ebook-mechanic-lib/pkg/ebmlib"
)

type fileV2 struct {
	Path       string                   `json:"path"`
	Status     string                   `json:"status"`
	Error      string                   `json:"error,omitempty"`
	Backup     string                   `json:"backup,omitempty"`
	Actions    []ebmlib.RepairAction    `json:"actions,omitempty"`
	Validation *ebmlib.ValidationReport `json:"validation,omitempty"`
	Issues     *int                     `json:"total_issues,omitempty"`
	Displayed  *int                     `json:"displayed_issues,omitempty"`
}

func issueCount(v *ebmlib.ValidationReport) int {
	if v == nil {
		return 0
	}
	return len(v.Errors) + len(v.Warnings) + len(v.Info)
}

// The v2 encoder emits each row once, in plan order, to the reserved handle.
func (o *ReportOptions) writeV2(b *operations.BatchResult) (err error) {
	if err = o.reserve(); err != nil {
		return err
	}
	var w io.Writer = os.Stdout
	if f := o.destination; f != nil {
		w = f
		o.destination = nil
		defer func() { err = errors.Join(err, f.Sync(), f.Close()) }()
	}
	header, err := json.Marshal(map[string]any{
		"schema_version": 2, "operation": b.Operation, "discovery_complete": true,
		"duration_ms": b.Duration.Milliseconds(), "planned": b.Total, "successful": len(b.Successful),
		"failed": len(b.Failed) - b.Unfinished(), "unfinished": b.Unfinished(), "outcomes": b.Counts,
	})
	if err != nil {
		return err
	}
	if _, err = w.Write(header[:len(header)-1]); err != nil {
		return err
	}
	if _, err = io.WriteString(w, ",\"files\":["); err != nil {
		return err
	}
	rows := make([]*operations.Result, 0, b.Total)
	for _, list := range [][]operations.Result{b.Valid, b.Failed} {
		for i := range list {
			r := &list[i]
			if !o.SummaryOnly || r.Repair != nil && r.Repair.BackupPath != "" {
				rows = append(rows, r)
			}
		}
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].FilePath < rows[j].FilePath })
	enc := json.NewEncoder(w)
	for i, r := range rows {
		if i > 0 {
			if _, err = io.WriteString(w, ","); err != nil {
				return err
			}
		}
		if o.spool != nil {
			if pos, ok := o.spool.rows[r.FilePath]; ok {
				if _, err = io.CopyN(w, io.NewSectionReader(o.spool.file, pos.start, pos.size), pos.size); err != nil {
					return err
				}
				continue
			}
		}
		row := o.row(r)
		if err = enc.Encode(row); err != nil {
			return err
		}
	}
	_, err = io.WriteString(w, "]}\n")
	return err
}

func (o *ReportOptions) row(r *operations.Result) fileV2 {
	row := fileV2{Path: r.FilePath, Status: r.Status}
	if r.Error != nil {
		row.Error = r.Error.Error()
	}
	v := r.Report
	if r.Repair != nil {
		row.Backup = r.Repair.BackupPath
		row.Actions = r.Repair.ActionsApplied
		v = r.Repair.Report
	}
	row.Validation = o.Filter.FilterReport(v)
	if !o.SummaryOnly {
		total, displayed := issueCount(v), issueCount(row.Validation)
		row.Issues = &total
		row.Displayed = &displayed
	}
	return row
}

// Keep only byte ranges in memory. Discovery produces unique paths.
// Skipped and preflight-failed files need no spool entry.
type byteRange struct{ start, size int64 }
type rowSpool struct {
	file   *os.File
	rows   map[string]byteRange
	offset int64
}

func (o *ReportOptions) startSpool() error {
	f, err := os.CreateTemp("", "ebm-report-*.jsonl")
	if err != nil {
		return err
	}
	o.spool = &rowSpool{file: f, rows: make(map[string]byteRange)}
	return nil
}
func (o *ReportOptions) storeRow(r operations.Result) error {
	data, err := json.Marshal(o.row(&r))
	if err != nil {
		return err
	}
	s := o.spool
	n, err := s.file.Write(append(data, '\n'))
	if err != nil {
		return err
	}
	s.rows[r.FilePath] = byteRange{s.offset, int64(n)}
	s.offset += int64(n)
	return nil
}
func (s *rowSpool) close() error {
	return errors.Join(s.file.Close(), os.Remove(s.file.Name()))
}
