package models

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/petergi/ebook-mechanic-lib/pkg/ebmlib"
)

func pdfRepairScreen(width, height int) ReportModel {
	return NewRepairReportModelWithValidation(&ebmlib.RepairResult{
		Success:        true,
		BackupPath:     "/Users/test/" + strings.Repeat("long directory/", 7) + ".ebm/backups/repair-3187299702/missing-end.pdf",
		ActionsApplied: []ebmlib.RepairAction{{Description: "Append missing %%EOF marker to end of file"}},
	}, &ebmlib.ValidationReport{IsValid: true}, width, height)
}

func checkRepairFrame(t *testing.T, m ReportModel) string {
	t.Helper()
	view := m.View()
	lines := strings.Split(view, "\n")
	if len(lines) > m.height {
		t.Fatalf("report has %d rows in %dx%d", len(lines), m.width, m.height)
	}
	for i, line := range lines {
		if w := ansi.StringWidth(line); w > m.width {
			t.Fatalf("row %d has %d cells, want at most %d: %q", i, w, m.width, line)
		}
		if strings.Count(line, "\x1b]8;;file:") != strings.Count(line, "\x1b]8;;\x1b\\")+strings.Count(line, "\x1b]8;;\a") {
			t.Fatalf("link spills out of row %d: %q", i, line)
		}
	}
	return ansi.Strip(view)
}

func TestPDFRepairReportFitsTerminal(t *testing.T) {
	for _, size := range [][2]int{{168, 39}, {80, 24}, {52, 24}} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			m := pdfRepairScreen(size[0], size[1])
			view := checkRepairFrame(t, m)
			for _, want := range []string{"Repair Report", "Repair successful", "Post-repair Validation", "Valid", "Errors", "Warnings", "Info", "Actions Applied", "%%EOF", "save", "open", "continue"} {
				if !strings.Contains(view, want) {
					t.Fatalf("missing %q in report:\n%s", want, view)
				}
			}
			if strings.Contains(view, "more") {
				t.Fatalf("unexpected scrolling:\n%s", view)
			}
			step(&m, press("j"))
			if m.viewportTop != 0 {
				t.Fatal("scrolled past content")
			}
		})
	}
}

func TestRepairScrollBoundsAndResize(t *testing.T) {
	m := pdfRepairScreen(40, 10)
	m.repairResult.BackupPath = "/" + strings.Repeat("修理 café ", 12) + "book.pdf"
	for i := 0; i < 20; i++ {
		m.repairResult.ActionsApplied = append(m.repairResult.ActionsApplied, ebmlib.RepairAction{Description: fmt.Sprintf("Action %02d", i)})
	}
	if !strings.Contains(checkRepairFrame(t, m), "more") {
		t.Fatal("missing scroll hint")
	}
	for range 60 {
		step(&m, tea.KeyMsg{Type: tea.KeyDown})
		checkRepairFrame(t, m)
	}
	last := m.viewportTop
	if !strings.Contains(m.View(), "Action 19") {
		t.Fatal("last action inaccessible")
	}
	step(&m, press("k"))
	if m.viewportTop != last-1 || strings.Contains(m.View(), "Action 19") {
		t.Fatal("scrolling back should work immediately")
	}
	step(&m, tea.WindowSizeMsg{Width: 168, Height: 55})
	if m.viewportTop != 0 || !strings.Contains(checkRepairFrame(t, m), "Repair successful") {
		t.Fatal("resize did not reveal the full report")
	}
	step(&m, ReportSaveMsg{Path: "/tmp/" + strings.Repeat("a", 240) + ".txt"})
	if s := checkRepairFrame(t, m); strings.Count(s, "saved") != 1 {
		t.Fatalf("expected one save message: %s", s)
	}
	for _, size := range [][2]int{{32, 8}, {17, 5}, {3, 2}, {80, 24}} {
		step(&m, tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		checkRepairFrame(t, m)
	}
}

func TestRepairFailureShowsRetainedBackup(t *testing.T) {
	m := NewRepairReportModel(&ebmlib.RepairResult{Error: errors.New("verification failed\x1b[3m"), BackupPath: "/tmp/kept.pdf"}, 80, 24)
	m.repairReport = &ebmlib.ValidationReport{}
	if view := checkRepairFrame(t, m); !strings.Contains(view, "kept.pdf") || !strings.Contains(view, `failed\u001b[3m`) {
		t.Fatal(view)
	}
	if view := m.View(); strings.Contains(view, "Post-repair") || !strings.Contains(view, "Invalid") {
		t.Fatal("a failed repair may only have the original validation result")
	}
}

func TestRepairRowsWithWideCharacters(t *testing.T) {
	m := pdfRepairScreen(80, 80)
	m.repairResult.BackupPath = "/tmp/" + strings.Repeat("東京📚", 12) + "/repaired.pdf"
	m.repairResult.ActionsApplied[0].Description = strings.Repeat("修理済み", 12)
	for width := 16; width <= 180; width++ {
		m.width = width
		view := checkRepairFrame(t, m)
		if strings.Count(view, "📚") != 12 || strings.Count(view, "修") != 12 {
			t.Fatalf("lost characters at width %d", width)
		}
	}
}
