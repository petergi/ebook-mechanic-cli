package cli

import (
	"fmt"
	"github.com/petergi/ebook-mechanic-cli/internal/report"
	"os"
	"strings"

	"github.com/petergi/ebook-mechanic-cli/internal/operations"
	"github.com/petergi/ebook-mechanic-lib/pkg/ebmlib"
)

// Severity represents issue severity levels
type Severity int

const (
	SeverityInfo Severity = iota
	SeverityWarning
	SeverityError
)

// ParseSeverity converts a string to Severity
func ParseSeverity(s string) (Severity, error) {
	switch strings.ToLower(s) {
	case "info":
		return SeverityInfo, nil
	case "warning":
		return SeverityWarning, nil
	case "error":
		return SeverityError, nil
	default:
		return SeverityInfo, fmt.Errorf("invalid severity: %s (valid: info, warning, error)", s)
	}
}

// SeverityFilter filters validation issues by severity
type SeverityFilter struct {
	MinSeverity *Severity
	Severities  map[Severity]bool
	MaxErrors   int
}

// NewSeverityFilter creates a filter from flags
func NewSeverityFilter(minSeverity string, severities []string, maxErrors int) (*SeverityFilter, error) {
	filter := &SeverityFilter{
		Severities: make(map[Severity]bool),
		MaxErrors:  maxErrors,
	}

	// Parse minimum severity
	if minSeverity != "" {
		sev, err := ParseSeverity(minSeverity)
		if err != nil {
			return nil, err
		}
		filter.MinSeverity = &sev
	}

	// Parse specific severities
	for _, s := range severities {
		sev, err := ParseSeverity(s)
		if err != nil {
			return nil, err
		}
		filter.Severities[sev] = true
	}

	return filter, nil
}

// FilterReport applies severity filtering to a validation report
func (f *SeverityFilter) FilterReport(report *ebmlib.ValidationReport) *ebmlib.ValidationReport {
	if report == nil {
		return nil
	}

	copyReport := *report
	filtered := &copyReport
	filtered.Errors = nil
	filtered.Warnings = nil
	filtered.Info = nil
	// Apply filters
	errorCount := 0

	// Filter errors
	if f.shouldInclude(SeverityError) {
		for _, err := range report.Errors {
			if f.MaxErrors > 0 && errorCount >= f.MaxErrors {
				break
			}
			filtered.Errors = append(filtered.Errors, err)
			errorCount++
		}
	}

	// Filter warnings
	if f.shouldInclude(SeverityWarning) {
		filtered.Warnings = append(filtered.Warnings, report.Warnings...)
	}

	// Filter info
	if f.shouldInclude(SeverityInfo) {
		filtered.Info = append(filtered.Info, report.Info...)
	}

	return filtered
}

func (f *SeverityFilter) shouldInclude(sev Severity) bool {
	// If specific severities are set, only include those
	if len(f.Severities) > 0 {
		return f.Severities[sev]
	}

	// If minimum severity is set, include this and higher severities
	if f.MinSeverity != nil {
		return sev >= *f.MinSeverity
	}

	// Include all by default
	return true
}

// ReportOptions contains options for report generation
type ReportOptions struct {
	Version      int
	Format       OutputFormat
	Formatter    Formatter
	Filter       *SeverityFilter
	OutputPath   string
	destination  *os.File
	spool        *rowSpool
	ColorEnabled bool
	Verbose      bool
	SummaryOnly  bool
}

// NewReportOptions creates report options from flags
func NewReportOptions(flags *RootFlags) (*ReportOptions, error) {
	if flags.MaxErrors < 0 {
		return nil, fmt.Errorf("max-errors cannot be negative")
	}
	format, err := ParseFormat(flags.Format)
	if err != nil {
		return nil, err
	}

	filter, err := NewSeverityFilter(flags.MinSeverity, flags.Severities, flags.MaxErrors)
	if err != nil {
		return nil, err
	}

	// Disable color for non-terminal output or if explicitly disabled
	colorEnabled := flags.Color
	if flags.Output != "" || format != FormatText {
		colorEnabled = false
	}

	return &ReportOptions{
		Format:       format,
		Formatter:    NewFormatter(format, colorEnabled),
		Filter:       filter,
		OutputPath:   flags.Output,
		ColorEnabled: colorEnabled,
		Verbose:      flags.Verbose,
		SummaryOnly:  false, // Default to false, batch commands will set it
	}, nil
}

// WriteReport writes a formatted and filtered validation report
func WriteReport(report *ebmlib.ValidationReport, opts *ReportOptions) error {
	if report == nil {
		return fmt.Errorf("no report to write")
	}

	// Apply severity filtering
	filtered := opts.Filter.FilterReport(report)

	// Format the report
	return opts.write(opts.Formatter.FormatValidation(filtered))
}

// WriteRepairReport writes a formatted repair result
func WriteRepairReport(result *ebmlib.RepairResult, report *ebmlib.ValidationReport, opts *ReportOptions) error {
	if result == nil {
		return fmt.Errorf("no repair result to write")
	}

	// Apply severity filtering to validation report if present
	var filtered *ebmlib.ValidationReport
	if report != nil {
		filtered = opts.Filter.FilterReport(report)
	}

	// Format the repair result
	return opts.write(opts.Formatter.FormatRepair(result, filtered))
}

// WriteBatchValidationReport writes a formatted batch validation result
func WriteBatchValidationReport(result *operations.BatchResult, opts *ReportOptions) error {
	if result == nil {
		return fmt.Errorf("no batch result to write")
	}

	if opts.Version == 2 {
		return opts.writeV2(result)
	}
	// Format the batch result
	return opts.write(opts.Formatter.FormatBatchValidation(opts.filteredBatch(result), opts.SummaryOnly))
}

// WriteBatchRepairReport writes a formatted batch repair result
func WriteBatchRepairReport(result *operations.BatchResult, opts *ReportOptions) error {
	if result == nil {
		return fmt.Errorf("no batch result to write")
	}

	if opts.Version == 2 {
		return opts.writeV2(result)
	}
	// Format the batch result
	return opts.write(opts.Formatter.FormatBatchRepair(opts.filteredBatch(result), opts.SummaryOnly))
}

// Reserve before the first mutation and retain the open handle through delivery.
func (o *ReportOptions) reserve() error {
	if o.OutputPath == "" || o.destination != nil {
		return nil
	}
	f, err := report.Create(o.OutputPath)
	if err != nil {
		return err
	}
	o.destination = f
	return nil
}
func (o *ReportOptions) close() {
	if o.destination != nil {
		_ = o.destination.Close()
		o.destination = nil
	}
}
func (o *ReportOptions) write(content string, formatErr error) error {
	if formatErr != nil {
		return fmt.Errorf("format report: %w", formatErr)
	}
	if o.OutputPath == "" {
		return WriteOutput(os.Stdout, content)
	}
	if err := o.reserve(); err != nil {
		return err
	}
	f := o.destination
	o.destination = nil
	return report.Write(f, content)
}

func (o *ReportOptions) filteredBatch(b *operations.BatchResult) *operations.BatchResult {
	if o.SummaryOnly || o.Filter == nil {
		return b
	}
	copyBatch := *b
	for _, group := range []*[]operations.Result{&copyBatch.Valid, &copyBatch.Invalid, &copyBatch.Errored, &copyBatch.Successful, &copyBatch.Failed} {
		rows := append([]operations.Result{}, (*group)...)
		for i, r := range rows {
			rows[i].Report = o.Filter.FilterReport(r.Report)
			if r.Repair != nil {
				repair := *r.Repair
				repair.Report = o.Filter.FilterReport(repair.Report)
				rows[i].Repair = &repair
			}
		}
		*group = rows
	}
	return &copyBatch
}
