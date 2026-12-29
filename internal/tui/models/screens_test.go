package models

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/charmbracelet/bubbles/progress"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/petergi/ebook-mechanic-cli/internal/operations"
	"github.com/petergi/ebook-mechanic-lib/pkg/ebmlib"
)

func press(s string) tea.KeyMsg { return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)} }
func step[T tea.Model](m *T, msg tea.Msg) tea.Cmd {
	next, cmd := (*m).Update(msg)
	*m = next.(T)
	return cmd
}
func TestScanLifecycle(t *testing.T) {
	t.Chdir(t.TempDir())
	const path = "library\x1b[3m"
	m := NewCalibreModel(path, 0, 0)
	m.RunID = 12
	if m.saveReport()() != nil || m.currentItems() != nil || m.currentEmptyAuthors() != nil || !strings.Contains(m.View(), "Discovering") {
		t.Fatal(m.View())
	}
	for _, cmd := range m.Init()().(tea.BatchMsg) {
		switch msg := cmd().(type) {
		case TickMsg:
			if step(&m, msg) == nil || m.spinner == 0 {
				t.Fatal("stalled spinner")
			}
		case CalibreScanMsg:
			if msg.LibraryPath != path || msg.RunID != 12 {
				t.Fatal(msg)
			}
		default:
			t.Fatalf("unexpected %T", msg)
		}
	}
	if _, ok := step(&m, press("q"))().(BackToMenuMsg); !ok {
		t.Fatal("cancel")
	}
	step(&m, CalibreScanProgressMsg{RunID: 11, Current: 5, Total: 6})
	if m.scanProgress != 0 {
		t.Fatal("stale progress")
	}
	step(&m, CalibreScanProgressMsg{RunID: 12, Current: 1, Total: 3, Author: "Ada"})
	if !strings.Contains(m.View(), "Ada") {
		t.Fatal(m.View())
	}
	r := &CalibreScanResult{LibraryPath: path, TotalBooks: 4, TotalAuthors: 3, EmptyAuthors: []string{"B", "C"}, EmptyBooks: []string{"empty"}, Warnings: []string{"warn|test"}}
	for _, name := range []string{"one", "two"} {
		b := CalibreBook{BookTitle: name, Author: "A|B", BookPath: "file", HasCover: true, HasOPF: true}
		r.BooksWithoutFiles = append(r.BooksWithoutFiles, b)
		b.EbookFiles = []string{"unsafe\x1b[3m.pdf"}
		b.HasCover = false
		b.HasOPF = false
		r.BooksWithoutMeta = append(r.BooksWithoutMeta, b)
	}
	step(&m, CalibreScanCompleteMsg{RunID: 11, Result: r})
	if !m.scanning {
		t.Fatal("stale result accepted")
	}
	step(&m, CalibreScanCompleteMsg{RunID: 12, Result: r})
	if m.GetScanResult() != r || step(&m, TickMsg{}) != nil {
		t.Fatal("completion")
	}
	for filter := 0; filter < 3; filter++ {
		step(&m, tea.WindowSizeMsg{Width: 110, Height: 12})
		if m.viewportSize < 1 || m.selectedFilter != filter || strings.Contains(m.View(), "\x1b[3m") {
			t.Fatal(m.View())
		}
		step(&m, press("j"))
		if m.viewportTop != 1 || !strings.Contains(m.View(), "2-2") {
			t.Fatal(m.View())
		}
		step(&m, press("k"))
		if m.viewportTop != 0 {
			t.Fatal(m.viewportTop)
		}
		step(&m, tea.WindowSizeMsg{Width: 100, Height: 55})
		if strings.Contains(m.View(), "\x1b[3m") {
			t.Fatal("control text in report")
		}
		step(&m, tea.KeyMsg{Type: tea.KeyTab})
	}
	msg := step(&m, press("s"))().(ReportSaveMsg)
	step(&m, msg)
	if msg.Error != nil || !strings.Contains(m.View(), "Saved") {
		t.Fatal(m.View(), msg)
	}
	raw, e := os.ReadFile(msg.Path)
	if e != nil || !strings.Contains(string(raw), "warn&#124;test") || strings.Contains(string(raw), "\x1b") {
		t.Fatal(string(raw), e)
	}
	step(&m, ReportSaveMsg{Error: errors.New("denied")})
	if !strings.Contains(m.View(), "denied") {
		t.Fatal(m.View())
	}
	if _, ok := step(&m, tea.KeyMsg{Type: tea.KeyEsc})().(BackToMenuMsg); !ok {
		t.Fatal("back")
	}
	m.scanResult = &CalibreScanResult{}
	for _, filter := range []int{0, 2} {
		m.selectedFilter = filter
		if !strings.Contains(m.View(), "recorded") {
			t.Fatal(m.View())
		}
	}
}
func TestSettingsBoundaries(t *testing.T) {
	m := NewSettingsModel(0, true, 0, 0)
	if m.Init() != nil || m.jobs != min(64, runtime.GOMAXPROCS(0)) {
		t.Fatal(m.jobs)
	}
	step(&m, tea.WindowSizeMsg{Width: 110, Height: 32})
	step(&m, press("k"))
	if m.selected != 2 {
		t.Fatal(m.selected)
	}
	step(&m, press("j"))
	if m.selected != 0 {
		t.Fatal(m.selected)
	}
	m.jobs = 1
	step(&m, press("-"))
	if m.jobs != 1 {
		t.Fatal(m.jobs)
	}
	m.jobs = 64
	step(&m, press("+"))
	if m.jobs != 64 || !strings.Contains(m.View(), "Batch jobs: 64") {
		t.Fatal(m.View())
	}
	if _, ok := step(&m, press("q"))().(BackToMenuMsg); !ok {
		t.Fatal("cancel")
	}
}
func TestBrowserSelectionAndScrolling(t *testing.T) {
	dir := t.TempDir()
	for i := range 11 {
		if e := os.WriteFile(filepath.Join(dir, fmt.Sprintf("%d.epub", i)), nil, 0600); e != nil {
			t.Fatal(e)
		}
	}
	for _, d := range []string{"A", "B"} {
		if e := os.Mkdir(filepath.Join(dir, d), 0700); e != nil {
			t.Fatal(e)
		}
	}
	if runtime.GOOS != "windows" {
		if e := os.Symlink(dir, filepath.Join(dir, "alias")); e != nil {
			t.Fatal(e)
		}
	}
	m := NewMultiSelectBrowserModel(dir, 0, 0)
	step(&m, tea.WindowSizeMsg{Width: 100, Height: 9})
	if m.viewportSize != 5 || !strings.Contains(m.View(), "more below") {
		t.Fatal(m.View())
	}
	step(&m, press("a"))
	if len(m.selectedFiles) != 11 || !strings.Contains(m.View(), "Selected") {
		t.Fatal(m.View())
	}
	m.selected = len(m.items) - 2
	step(&m, tea.KeyMsg{Type: tea.KeyEnter})
	m.selected++
	step(&m, press(" "))
	if len(m.selectedFiles) != 9 || !strings.Contains(m.View(), "more above") {
		t.Fatal(m.View())
	}
	step(&m, press("A"))
	if len(m.selectedFiles) != 0 {
		t.Fatal("clear")
	}
	m.viewportTop = 2
	if !strings.Contains(m.View(), "above and below") {
		t.Fatal(m.View())
	}
	m.viewportTop = -1
	m.selected = 0
	m.updateViewport()
	if m.viewportTop != 0 {
		t.Fatal(m.viewportTop)
	}
	b := NewBatchBrowserModel(dir, 90, 10)
	if !strings.Contains(b.View(), "select dir") {
		t.Fatal(b.View())
	}
	failure := NewBrowserModel(filepath.Join(dir, "missing\x1b[3m"), 100, 32).View()
	if !strings.Contains(failure, "Error reading") || strings.Contains(failure, "\x1b[3m") {
		t.Fatal(failure)
	}
}
func TestBatchProgressStates(t *testing.T) {
	for _, op := range []string{"Batch Validation", "Batch Repair"} {
		m := NewProgressModel(op, "", 0, 0, 0)
		if !strings.Contains(m.View(), "ebooks") {
			t.Fatal(m.View())
		}
		step(&m, ProgressUpdateMsg{CurrentFile: "part.pdf"})
		if !strings.Contains(m.View(), "part.pdf") {
			t.Fatal(m.View())
		}
		step(&m, progress.FrameMsg{})
		step(&m, OperationDoneMsg{Result: operations.BatchResult{Total: 1, Failed: []operations.Result{{Error: os.ErrInvalid}}}})
		if !strings.Contains(m.View(), "Review required") {
			t.Fatal(m.View())
		}
	}
}

func TestReportReviewAndDelivery(t *testing.T) {
	t.Chdir(t.TempDir())
	issue := ebmlib.ValidationError{Code: "bad", Message: "check part"}
	v := &ebmlib.ValidationReport{FilePath: "file", Errors: []ebmlib.ValidationError{issue}, Warnings: []ebmlib.ValidationError{issue}, Info: []ebmlib.ValidationError{issue}}
	good := &ebmlib.ValidationReport{IsValid: true, FilePath: "valid"}
	failed := &ebmlib.RepairResult{Error: errors.New("manual"), BackupPath: "kept.pdf"}
	fixed := &ebmlib.RepairResult{Success: true, BackupPath: "exact.pdf", ActionsApplied: []ebmlib.RepairAction{{Description: "applied"}}}
	unchanged := &ebmlib.RepairResult{Success: true}
	rows := []operations.Result{{FilePath: "unchanged", Repair: unchanged}, {FilePath: "repaired", Repair: fixed}, {FilePath: "invalid", Repair: failed}, {FilePath: "manual", Error: operations.ErrManual, Repair: failed}, {FilePath: "cancelled", Error: context.Canceled}, {FilePath: "valid", Report: good}, {FilePath: "invalid", Report: v}}
	b := operations.AggregateResults(rows, 0, operations.OperationRepair)
	b.RemovedFiles = []string{"legacy"}
	b.MovedFiles = []string{"legacy"}
	for _, tc := range []struct {
		m    ReportModel
		want string
	}{
		{NewReportModel(v, 0, 0), "check part"},
		{NewRepairReportModelWithValidation(failed, v, 0, 0), "kept.pdf"},
		{NewRepairReportModelWithValidation(fixed, good, 0, 0), "applied"},
		{NewRepairReportModel(unchanged, 0, 0), "Unchanged"},
		{NewBatchReportModel(&b, 0, 0), "kept.pdf"},
	} {
		m := tc.m
		if m.reportType == "batch" {
			for _, key := range []string{"1", "2", "3", "4"} {
				step(&m, press(key))
				if m.View() == "" {
					t.Fatal(key)
				}
			}
			if !strings.Contains(m.formatBatchItem(b.Valid[0], "valid"), "Unchanged") {
				t.Fatal("misreported no-op")
			}
		}
		step(&m, tea.WindowSizeMsg{Width: 100, Height: 44})
		if m.View() == "" {
			t.Fatal("empty report")
		}
		step(&m, ReportSaveMsg{Error: errors.New("denied")})
		step(&m, ReportOpenMsg{Error: errors.New("unreadable")})
		if s := m.View(); !strings.Contains(s, "denied") || !strings.Contains(s, "unreadable") {
			t.Fatal(s)
		}
		step(&m, ReportOpenMsg{})
		saved := step(&m, press("o"))().(ReportSaveMsg)
		if saved.Error != nil {
			t.Fatal(saved.Error)
		}
		if cmd := step(&m, saved); cmd == nil || m.openAfterSave {
			t.Fatal("missing open request")
		}
		step(&m, ReportSaveTimeoutMsg{})
		if !strings.Contains(m.View(), "saved") || step(&m, press("o")) == nil {
			t.Fatal(m.View())
		}
		data, err := os.ReadFile(saved.Path)
		if err != nil || !strings.Contains(string(data), tc.want) {
			t.Fatal(string(data), err)
		}
	}
	for _, m := range []ReportModel{NewBatchReportModel(nil, 0, 0), NewRepairReportModel(nil, 0, 0), NewReportModel(nil, 0, 0)} {
		for _, key := range []string{"s", "o"} {
			msg := step(&m, press(key))().(ReportSaveMsg)
			if msg.Error == nil || step(&m, msg) != nil || m.openAfterSave {
				t.Fatal("saved empty report", key)
			}
		}
	}
	for _, tc := range []struct {
		rows []operations.Result
		op   operations.OperationType
		want string
	}{
		{rows[0:1], operations.OperationRepair, "No repairs needed"},
		{rows[:2], operations.OperationRepair, "All repairs successful"},
		{rows[1:2], operations.OperationRepair, "All repairs successful"},
		{rows[4:5], operations.OperationRepair, "unfinished"},
		{rows[5:6], operations.OperationValidate, "successfully"},
		{nil, operations.OperationValidate, "No books processed"},
	} {
		summary := operations.AggregateResults(tc.rows, 0, tc.op)
		m := NewBatchReportModel(&summary, 100, 40)
		if s := m.View(); !strings.Contains(s, tc.want) {
			t.Fatal(tc.want, s)
		}
		step(&m, press("1"))
		if !strings.Contains(m.View(), "No items") {
			t.Fatal(m.View())
		}
	}
}
func TestLongReportViews(t *testing.T) {
	v := &ebmlib.ValidationReport{Errors: make([]ebmlib.ValidationError, 24)}
	b := operations.BatchResult{Total: 24, Valid: make([]operations.Result, 24)}
	r := &ebmlib.RepairResult{Success: true, ActionsApplied: make([]ebmlib.RepairAction, 24)}
	for _, m := range []ReportModel{NewReportModel(v, 0, 0), NewBatchReportModel(&b, 0, 0), NewRepairReportModelWithValidation(r, v, 0, 0)} {
		m.viewportTop = 2
		if s := m.View(); !strings.Contains(s, "more") {
			t.Fatal(s)
		}
		m.viewportTop = 99
		if m.View() == "" {
			t.Fatal("empty view after resizing")
		}
	}
}
