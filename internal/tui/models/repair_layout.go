package models

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/petergi/ebook-mechanic-cli/internal/report"
	"github.com/petergi/ebook-mechanic-cli/internal/tui/styles"
)

var repairFrame = styles.BorderStyle.Padding(0, 1)

// Wrap once at the frame's inner width. Scroll by the rows the terminal will
// actually display, with one line each for the title and keyboard shortcuts.
func (m ReportModel) repairRows() []string {
	width := max(1, m.width-repairFrame.GetHorizontalFrameSize())
	r := m.repairResult
	if r == nil {
		return nil
	}
	heading := styles.KeyStyle.Render
	var parts []string
	if m.openStatusShow && m.openError != nil {
		parts = append(parts, m.renderOpenStatusLine())
	}
	if m.saveStatusShow && m.savedReportPath != "" {
		parts = append(parts, styles.RenderSuccess("Report saved"), m.makeClickable(m.savedReportPath), "")
	} else if m.saveStatusShow {
		parts = append(parts, m.renderSaveStatusLine(), "")
	}
	switch {
	case !r.Success:
		parts = append(parts, styles.RenderError("Repair failed"))
		if r.Error != nil {
			parts = append(parts, report.Plain(r.Error.Error()))
		}
	case len(r.ActionsApplied) == 0:
		parts = append(parts, styles.RenderSuccess("Already valid, unchanged"))
	default:
		parts = append(parts, styles.RenderSuccess("Repair successful!"))
	}
	if r.BackupPath != "" {
		parts = append(parts, "", heading("Backup"), m.makeClickable(r.BackupPath))
	}
	if v := m.repairReport; v != nil {
		label := "Validation"
		if r.Success && len(r.ActionsApplied) > 0 {
			label = "Post-repair Validation"
		}
		status := styles.ErrorStyle.Render("Invalid")
		if v.IsValid {
			status = styles.SuccessStyle.Render("Valid")
		}
		parts = append(parts, "", heading(label),
			fmt.Sprintf("%s  Errors %d   Warnings %d   Info %d", status, v.ErrorCount(), v.WarningCount(), v.InfoCount()))
	}
	if len(r.ActionsApplied) > 0 {
		parts = append(parts, "", heading("Actions Applied"))
		for _, action := range r.ActionsApplied {
			parts = append(parts, styles.IconCheck+" "+report.Plain(action.Description))
		}
	}
	content := lipgloss.NewStyle().Width(width).Render(strings.Join(parts, "\n"))
	return strings.Split(content, "\n")
}

func (m *ReportModel) clampRepairScroll() {
	if m.reportType == "repair" {
		m.viewportTop = min(m.viewportTop, max(0, len(m.repairRows())-m.viewportSize))
	}
}

func (m ReportModel) renderRepairReport() string {
	if m.repairResult == nil {
		return styles.RenderError("No repair result available")
	}
	if m.width < 16 || m.height < 5 {
		return ansi.Truncate("Resize to view repair report", max(0, m.width), "")
	}
	lines := m.repairRows()
	start := min(m.viewportTop, max(0, len(lines)-m.viewportSize))
	end := min(len(lines), start+m.viewportSize)
	title := "Repair Report"
	if len(lines) > m.viewportSize {
		title += fmt.Sprintf("  ·  more  %d–%d of %d", start+1, end, len(lines))
	}
	help := "↑/↓ scroll   s save   o open   enter continue"
	if m.width < ansi.StringWidth(help) {
		help = "↑/↓  s save  o open  ↵ back"
	}
	return lipgloss.JoinVertical(lipgloss.Left,
		styles.KeyStyle.Render(ansi.Truncate(title, m.width, "…")),
		repairFrame.Render(strings.Join(lines[start:end], "\n")),
		styles.DescStyle.Render(ansi.Truncate(help, m.width, "…")),
	)
}
