package cli

import (
	"encoding/json"
	"fmt"
	safe "github.com/petergi/ebook-mechanic-cli/internal/report"
	"io"
	"strings"
	"time"

	"github.com/fatih/color"
	"github.com/petergi/ebook-mechanic-cli/internal/operations"
	"github.com/petergi/ebook-mechanic-lib/pkg/ebmlib"
)

// OutputFormat represents the type of output format
type OutputFormat int

const (
	FormatText OutputFormat = iota
	FormatJSON
	FormatMarkdown
)

// ParseFormat converts a string to OutputFormat
func ParseFormat(s string) (OutputFormat, error) {
	switch strings.ToLower(s) {
	case "text":
		return FormatText, nil
	case "json":
		return FormatJSON, nil
	case "markdown", "md":
		return FormatMarkdown, nil
	default:
		return FormatText, fmt.Errorf("invalid format: %s (valid: text, json, markdown)", s)
	}
}

// Formatter defines the interface for output formatters
type Formatter interface {
	FormatValidation(report *ebmlib.ValidationReport) string
	FormatRepair(result *ebmlib.RepairResult, report *ebmlib.ValidationReport) string
	FormatBatchValidation(result *operations.BatchResult, summaryOnly bool) string
	FormatBatchRepair(result *operations.BatchResult, summaryOnly bool) string
}

// NewFormatter creates a formatter based on format and options
func NewFormatter(format OutputFormat, colorEnabled bool) Formatter {
	switch format {
	case FormatJSON:
		return &JSONFormatter{}
	case FormatMarkdown:
		return &MarkdownFormatter{}
	default:
		return &TextFormatter{ColorEnabled: colorEnabled}
	}
}

// TextFormatter formats output as human-readable text
type TextFormatter struct {
	ColorEnabled bool
}

func (f *TextFormatter) FormatValidation(report *ebmlib.ValidationReport) string {
	var b strings.Builder

	// Header
	b.WriteString(f.header("Validation Report"))
	b.WriteString("\n")
	b.WriteString(f.field("File", safe.Plain(report.FilePath)))
	b.WriteString("\n")

	// Overall status
	if report.IsValid {
		b.WriteString(f.success("✓ File is valid!"))
	} else {
		b.WriteString(f.error("✗ File has errors"))
	}
	b.WriteString("\n\n")

	// Summary
	b.WriteString(f.subheader("Summary"))
	b.WriteString(f.field("Errors", fmt.Sprintf("%d", report.ErrorCount())))
	b.WriteString(f.field("Warnings", fmt.Sprintf("%d", report.WarningCount())))
	b.WriteString(f.field("Info", fmt.Sprintf("%d", report.InfoCount())))
	b.WriteString("\n")

	// Issues
	if len(report.Errors) > 0 {
		b.WriteString(f.subheader("Errors"))
		for _, err := range report.Errors {
			b.WriteString(f.formatIssue(err, "error"))
		}
		b.WriteString("\n")
	}

	if len(report.Warnings) > 0 {
		b.WriteString(f.subheader("Warnings"))
		for _, warn := range report.Warnings {
			b.WriteString(f.formatIssue(warn, "warning"))
		}
		b.WriteString("\n")
	}

	if len(report.Info) > 0 {
		b.WriteString(f.subheader("Information"))
		for _, info := range report.Info {
			b.WriteString(f.formatIssue(info, "info"))
		}
		b.WriteString("\n")
	}

	return b.String()
}

func (f *TextFormatter) FormatRepair(result *ebmlib.RepairResult, report *ebmlib.ValidationReport) string {
	var b strings.Builder

	// Header
	b.WriteString(f.header("Repair Report"))
	b.WriteString("\n")

	// Status
	if result.Success {
		if len(result.ActionsApplied) == 0 {
			b.WriteString(f.success("✓ Already valid, unchanged"))
		} else {
			b.WriteString(f.success("✓ Repair successful!"))
		}
	} else {
		b.WriteString(f.error("✗ Repair failed"))
		if result.Error != nil {
			b.WriteString("\n")
			b.WriteString(f.error(safe.Plain(result.Error.Error())))
		}
	}
	b.WriteString("\n\n")

	// Backup path
	if result.BackupPath != "" {
		b.WriteString(f.field("Backup", safe.Plain(result.BackupPath)))
		b.WriteString("\n")
	}

	// Actions applied
	if len(result.ActionsApplied) > 0 {
		b.WriteString(f.subheader("Actions Applied"))
		for _, action := range result.ActionsApplied {
			b.WriteString(f.success("  ✓ " + safe.Plain(action.Description)))
			b.WriteString("\n")
		}
		b.WriteString("\n")
	}

	// Include validation report if present
	if report != nil {
		b.WriteString("\n")
		b.WriteString(f.FormatValidation(report))
	}

	return b.String()
}

func (f *TextFormatter) formatIssue(issue ebmlib.ValidationError, issueType string) string {
	var icon, prefix string
	if f.ColorEnabled {
		switch issueType {
		case "error":
			icon = color.RedString("✗")
			prefix = color.RedString("[%s]", safe.Plain(issue.Code))
		case "warning":
			icon = color.YellowString("⚠")
			prefix = color.YellowString("[%s]", safe.Plain(issue.Code))
		case "info":
			icon = color.CyanString("ℹ")
			prefix = color.CyanString("[%s]", safe.Plain(issue.Code))
		}
	} else {
		icon = "•"
		prefix = fmt.Sprintf("[%s]", safe.Plain(issue.Code))
	}

	line := fmt.Sprintf("  %s %s %s\n", icon, prefix, safe.Plain(issue.Message))

	if issue.Location != nil {
		location := fmt.Sprintf("      Location: %s", safe.Plain(issue.Location.File))
		if issue.Location.Line > 0 {
			location += fmt.Sprintf(":%d", issue.Location.Line)
		}
		line += f.muted(location) + "\n"
	}

	return line
}

func (f *TextFormatter) header(s string) string {
	if f.ColorEnabled {
		return color.New(color.Bold, color.FgCyan).Sprintf("═══ %s ═══\n", s)
	}
	return fmt.Sprintf("=== %s ===\n", s)
}

func (f *TextFormatter) subheader(s string) string {
	if f.ColorEnabled {
		return color.New(color.Bold).Sprintf("%s:\n", s)
	}
	return fmt.Sprintf("%s:\n", s)
}

func (f *TextFormatter) field(key, value string) string {
	if f.ColorEnabled {
		return fmt.Sprintf("  %s: %s\n", color.CyanString(key), value)
	}
	return fmt.Sprintf("  %s: %s\n", key, value)
}

func (f *TextFormatter) success(s string) string {
	if f.ColorEnabled {
		return color.GreenString(s)
	}
	return s
}

func (f *TextFormatter) error(s string) string {
	if f.ColorEnabled {
		return color.RedString(s)
	}
	return s
}

func (f *TextFormatter) muted(s string) string {
	if f.ColorEnabled {
		return color.New(color.Faint).Sprint(s)
	}
	return s
}

func (f *TextFormatter) FormatBatchValidation(result *operations.BatchResult, summaryOnly bool) string {
	var b strings.Builder

	// Header
	b.WriteString(f.header("Batch Validation Report"))
	b.WriteString("\n")

	// Summary
	b.WriteString(f.subheader("Summary"))
	b.WriteString(f.field("Total Files", fmt.Sprintf("%d", result.Total)))
	b.WriteString(f.field("Valid", fmt.Sprintf("%d", len(result.Valid))))
	b.WriteString(f.field("Invalid", fmt.Sprintf("%d", len(result.Invalid))))
	if n := len(result.Errored) - result.Unfinished(); n > 0 {
		b.WriteString(f.field("System Errors", fmt.Sprintf("%d", n)))
	}
	if n := result.Unfinished(); n > 0 {
		fmt.Fprintf(&b, "Unfinished: %d\n", n)
	}
	b.WriteString(f.field("Duration", result.Duration.Round(time.Millisecond).String()))
	b.WriteString("\n")

	// Overall status
	if len(result.Invalid) == 0 && len(result.Errored) == 0 {
		b.WriteString(f.success("✓ All files are valid!"))
	} else {
		b.WriteString(f.error(fmt.Sprintf("✗ Found %d invalid file(s)", len(result.Invalid))))
		if len(result.Errored) > 0 {
			b.WriteString("\n")
			b.WriteString(f.error(fmt.Sprintf("⚠ Encountered %d failed or unfinished file(s)", len(result.Errored))))
		}
	}
	b.WriteString("\n\n")

	// Problematic files (Invalid or Errored)
	if !summaryOnly && (len(result.Invalid) > 0 || len(result.Errored) > 0) {
		b.WriteString(f.subheader("Issues Found"))

		// List system errors first
		for _, r := range result.Errored {
			fileName := safe.Plain(r.FilePath)
			b.WriteString(f.error(fmt.Sprintf("  ⚠ %s: %s: %s\n", fileName, r.Status, safe.Plain(fmt.Sprint(r.Error)))))
		}

		// List invalid files
		for _, r := range result.Invalid {
			fileName := safe.Plain(r.FilePath)
			if r.Report != nil && !r.Report.IsValid {
				b.WriteString(f.error(fmt.Sprintf("  ✗ %s: %d errors\n", fileName, r.Report.ErrorCount())))
			}
		}
		b.WriteString("\n")
	}

	return b.String()
}

func (f *TextFormatter) FormatBatchRepair(result *operations.BatchResult, summaryOnly bool) string {
	var b strings.Builder

	// Header
	b.WriteString(f.header("Batch Repair Report"))
	b.WriteString("\n")

	// Summary
	b.WriteString(f.subheader("Summary"))
	b.WriteString(f.field("Total Files", fmt.Sprintf("%d", result.Total)))
	b.WriteString(f.field("Successfully Repaired", fmt.Sprintf("%d", result.RepairsSucceeded)))
	b.WriteString(f.field("Repair Failed", fmt.Sprintf("%d", len(result.Invalid))))
	if result.RepairsNoOp > 0 {
		b.WriteString(f.field("No-Op Repairs", fmt.Sprintf("%d", result.RepairsNoOp)))
	}
	if n := len(result.Errored) - result.Unfinished(); n > 0 {
		b.WriteString(f.field("System Errors", fmt.Sprintf("%d", n)))
	}
	if n := result.Unfinished(); n > 0 {
		fmt.Fprintf(&b, "Unfinished: %d\n", n)
	}
	b.WriteString(f.field("Duration", result.Duration.Round(time.Millisecond).String()))
	b.WriteString("\n")

	// Overall status
	if len(result.Invalid) == 0 && len(result.Errored) == 0 {
		b.WriteString(f.success("✓ All files verified."))
	} else {
		b.WriteString(f.error(fmt.Sprintf("✗ %d file(s) failed to repair", len(result.Failed))))
		if len(result.Errored) > 0 {
			b.WriteString("\n")
			b.WriteString(f.error(fmt.Sprintf("⚠ Encountered %d failed or unfinished file(s)", len(result.Errored))))
		}
	}
	b.WriteString("\n\n")

	// Problematic files
	if !summaryOnly && (len(result.Invalid) > 0 || len(result.Errored) > 0) {
		b.WriteString(f.subheader("Issues Found"))

		// List system errors first
		for _, r := range result.Errored {
			fileName := safe.Plain(r.FilePath)
			b.WriteString(f.error(fmt.Sprintf("  ⚠ %s: %s: %s\n", fileName, r.Status, safe.Plain(fmt.Sprint(r.Error)))))
		}

		// List failed repairs
		for _, r := range result.Invalid {
			fileName := safe.Plain(r.FilePath)
			errMsg := "unknown error"
			if r.Error != nil {
				errMsg = safe.Plain(r.Error.Error())
			} else if r.Repair != nil && r.Repair.Error != nil {
				errMsg = safe.Plain(r.Repair.Error.Error())
			}
			b.WriteString(f.error(fmt.Sprintf("  ✗ %s: %s\n", fileName, errMsg)))
		}
		b.WriteString("\n")
	}

	if !summaryOnly {
		for _, group := range [][]operations.Result{result.Valid, result.Failed} {
			for _, row := range group {
				if row.Repair != nil && row.Repair.BackupPath != "" {
					fmt.Fprintf(&b, "- %s (%s) backup %s\n", safe.Plain(row.FilePath), row.Status, safe.Plain(row.Repair.BackupPath))
				}
			}
		}
	}
	return b.String()
}

// JSONFormatter formats output as JSON
type JSONFormatter struct{}

func (f *JSONFormatter) FormatValidation(report *ebmlib.ValidationReport) string {
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return fmt.Sprintf(`{"error": "failed to marshal report: %s"}`, err)
	}
	return string(data)
}

func (f *JSONFormatter) FormatRepair(result *ebmlib.RepairResult, report *ebmlib.ValidationReport) string {
	output := map[string]interface{}{
		"success":         result.Success,
		"actions_applied": result.ActionsApplied,
	}

	if result.BackupPath != "" {
		output["backup_path"] = result.BackupPath
	}

	if result.Error != nil {
		output["error"] = result.Error.Error()
	}

	if report != nil {
		output["validation_report"] = report
	}

	data, err := json.MarshalIndent(output, "", "  ")
	if err != nil {
		return fmt.Sprintf(`{"error": "failed to marshal result: %s"}`, err)
	}
	return string(data)
}

func (f *JSONFormatter) FormatBatchValidation(result *operations.BatchResult, summaryOnly bool) string {
	output := map[string]interface{}{
		"total":    result.Total,
		"repaired": result.RepairsSucceeded, "unchanged": result.RepairsNoOp, "invalid": len(result.Invalid), "errored": len(result.Errored),
		"successful": len(result.Successful),
		"failed":     len(result.Failed),
		"no_op":      result.RepairsNoOp,
		"duration":   result.Duration.Milliseconds(),
	}

	output["outcomes"] = result.Counts
	output["unfinished"] = result.Unfinished()
	if !summaryOnly {
		output["results"] = result
	}

	data, err := json.MarshalIndent(output, "", "  ")
	if err != nil {
		return fmt.Sprintf(`{"error": "failed to marshal batch result: %s"}`, err)
	}
	return string(data)
}

func (f *JSONFormatter) FormatBatchRepair(result *operations.BatchResult, summaryOnly bool) string {
	output := map[string]interface{}{
		"total":    result.Total,
		"repaired": result.RepairsSucceeded, "unchanged": result.RepairsNoOp, "invalid": len(result.Invalid), "errored": len(result.Errored),
		"successful": len(result.Successful),
		"failed":     len(result.Failed),
		"duration":   result.Duration.Milliseconds(),
	}

	output["outcomes"] = result.Counts
	output["unfinished"] = result.Unfinished()
	if !summaryOnly {
		output["results"] = result
	}

	data, err := json.MarshalIndent(output, "", "  ")
	if err != nil {
		return fmt.Sprintf(`{"error": "failed to marshal batch result: %s"}`, err)
	}
	return string(data)
}

// MarkdownFormatter formats output as GitHub-flavored Markdown
type MarkdownFormatter struct{}

func (f *MarkdownFormatter) FormatValidation(report *ebmlib.ValidationReport) string {
	var b strings.Builder

	// Header
	b.WriteString("# Validation Report\n\n")
	fmt.Fprintf(&b, "**File:** `%s`\n\n", safe.Markdown(report.FilePath))

	// Status
	if report.IsValid {
		b.WriteString("**Status:** ✅ Valid\n\n")
	} else {
		b.WriteString("**Status:** ❌ Has Errors\n\n")
	}

	// Summary table
	b.WriteString("## Summary\n\n")
	b.WriteString("| Type | Count |\n")
	b.WriteString("|------|-------|\n")
	fmt.Fprintf(&b, "| Errors | %d |\n", report.ErrorCount())
	fmt.Fprintf(&b, "| Warnings | %d |\n", report.WarningCount())
	fmt.Fprintf(&b, "| Info | %d |\n\n", report.InfoCount())

	// Issues
	if len(report.Errors) > 0 {
		b.WriteString("## Errors\n\n")
		for _, err := range report.Errors {
			b.WriteString(f.formatIssue(err))
		}
		b.WriteString("\n")
	}

	if len(report.Warnings) > 0 {
		b.WriteString("## Warnings\n\n")
		for _, warn := range report.Warnings {
			b.WriteString(f.formatIssue(warn))
		}
		b.WriteString("\n")
	}

	if len(report.Info) > 0 {
		b.WriteString("## Information\n\n")
		for _, info := range report.Info {
			b.WriteString(f.formatIssue(info))
		}
		b.WriteString("\n")
	}

	return b.String()
}

func (f *MarkdownFormatter) FormatRepair(result *ebmlib.RepairResult, report *ebmlib.ValidationReport) string {
	var b strings.Builder

	// Header
	b.WriteString("# Repair Report\n\n")

	// Status
	if result.Success {
		if len(result.ActionsApplied) == 0 {
			b.WriteString("**Status:** Already valid, unchanged\n\n")
		} else {
			b.WriteString("**Status:** ✅ Repair Successful\n\n")
		}
	} else {
		b.WriteString("**Status:** ❌ Repair Failed\n\n")
		if result.Error != nil {
			fmt.Fprintf(&b, "**Error:** %s\n\n", safe.Markdown(result.Error.Error()))
		}
	}

	// Backup
	if result.BackupPath != "" {
		fmt.Fprintf(&b, "**Backup:** `%s`\n\n", safe.Markdown(result.BackupPath))
	}

	// Actions
	if len(result.ActionsApplied) > 0 {
		b.WriteString("## Actions Applied\n\n")
		for _, action := range result.ActionsApplied {
			fmt.Fprintf(&b, "- ✅ %s\n", safe.Markdown(action.Description))
		}
		b.WriteString("\n")
	}

	// Validation report
	if report != nil {
		b.WriteString("---\n\n")
		b.WriteString(f.FormatValidation(report))
	}

	return b.String()
}

func (f *MarkdownFormatter) formatIssue(issue ebmlib.ValidationError) string {
	line := fmt.Sprintf("- **[%s]** %s", safe.Markdown(issue.Code), safe.Markdown(issue.Message))

	if issue.Location != nil {
		location := fmt.Sprintf("`%s", safe.Markdown(issue.Location.File))
		if issue.Location.Line > 0 {
			location += fmt.Sprintf(":%d", issue.Location.Line)
		}
		location += "`"
		line += fmt.Sprintf("\n  - Location: %s", location)
	}

	return line + "\n"
}

func (f *MarkdownFormatter) FormatBatchValidation(result *operations.BatchResult, summaryOnly bool) string {
	var b strings.Builder

	// Header
	b.WriteString("# Batch Validation Report\n\n")

	// Summary table
	b.WriteString("## Summary\n\n")
	b.WriteString("| Metric | Value |\n")
	b.WriteString("|--------|-------|\n")
	fmt.Fprintf(&b, "| Total Files | %d |\n", result.Total)
	fmt.Fprintf(&b, "| Successful | %d |\n", len(result.Successful))
	fmt.Fprintf(&b, "| Failed | %d |\n", len(result.Failed))
	if result.RepairsNoOp > 0 {
		fmt.Fprintf(&b, "| No-Op Repairs | %d |\n", result.RepairsNoOp)
	}
	if n := result.Unfinished(); n > 0 {
		fmt.Fprintf(&b, "| Unfinished | %d |\n", n)
	}
	fmt.Fprintf(&b, "| Duration | %s |\n\n", result.Duration.Round(time.Millisecond))

	// Status
	if len(result.Failed) == 0 {
		b.WriteString("**Status:** ✅ All files valid\n\n")
	} else {
		fmt.Fprintf(&b, "**Status:** ❌ %d file(s) have errors\n\n", len(result.Failed))
	}

	// Failed files
	if !summaryOnly && len(result.Failed) > 0 {
		b.WriteString("## Failed Files\n\n")
		for _, r := range result.Failed {
			fileName := safe.Markdown(r.FilePath)
			if r.Error != nil {
				fmt.Fprintf(&b, "- ❌ **%s**: %s\n", fileName, safe.Markdown(fmt.Sprint(r.Error)))
			} else if r.Report != nil && !r.Report.IsValid {
				fmt.Fprintf(&b, "- ❌ **%s**: %d errors\n", fileName, r.Report.ErrorCount())
			}
		}
		b.WriteString("\n")
	}

	return b.String()
}

func (f *MarkdownFormatter) FormatBatchRepair(result *operations.BatchResult, summaryOnly bool) string {
	var b strings.Builder

	// Header
	b.WriteString("# Batch Repair Report\n\n")

	// Summary table
	b.WriteString("## Summary\n\n")
	b.WriteString("| Metric | Value |\n")
	b.WriteString("|--------|-------|\n")
	fmt.Fprintf(&b, "| Total Files | %d |\n", result.Total)
	fmt.Fprintf(&b, "| Successful | %d |\n", len(result.Successful))
	fmt.Fprintf(&b, "| Failed | %d |\n", len(result.Failed))
	if n := result.Unfinished(); n > 0 {
		fmt.Fprintf(&b, "| Unfinished | %d |\n", n)
	}
	fmt.Fprintf(&b, "| Duration | %s |\n\n", result.Duration.Round(time.Millisecond))

	fmt.Fprintf(&b, "Repaired %d, unchanged %d.\n\n", result.RepairsSucceeded, result.RepairsNoOp)
	// Status
	if len(result.Failed) == 0 {
		b.WriteString("**Status:** ✅ All files verified\n\n")
	} else {
		fmt.Fprintf(&b, "**Status:** ❌ %d file(s) failed to repair\n\n", len(result.Failed))
	}

	// Failed files
	if !summaryOnly && len(result.Failed) > 0 {
		b.WriteString("## Failed Files\n\n")
		for _, r := range result.Failed {
			fileName := safe.Markdown(r.FilePath)
			if r.Error != nil {
				fmt.Fprintf(&b, "- ❌ **%s**: %s\n", fileName, safe.Markdown(fmt.Sprint(r.Error)))
			} else if r.Repair != nil && !r.Repair.Success {
				errMsg := "unknown error"
				if r.Repair.Error != nil {
					errMsg = safe.Markdown(r.Repair.Error.Error())
				}
				fmt.Fprintf(&b, "- ❌ **%s**: %s\n", fileName, errMsg)
			}
		}
		b.WriteString("\n")
	}

	if !summaryOnly {
		for _, group := range [][]operations.Result{result.Valid, result.Failed} {
			for _, row := range group {
				if row.Repair != nil && row.Repair.BackupPath != "" {
					fmt.Fprintf(&b, "- %s (%s) backup %s\n", safe.Markdown(row.FilePath), row.Status, safe.Markdown(row.Repair.BackupPath))
				}
			}
		}
	}
	return b.String()
}

// WriteOutput writes formatted output to a writer or file
func WriteOutput(w io.Writer, content string) error {
	_, err := fmt.Fprint(w, content)
	return err
}
