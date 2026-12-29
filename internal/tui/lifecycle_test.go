package tui

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/petergi/ebook-mechanic-cli/internal/operations"
	"github.com/petergi/ebook-mechanic-cli/internal/tui/models"
	"github.com/petergi/ebook-mechanic-lib/pkg/ebmlib"
)

func send(a *App, msg tea.Msg) tea.Cmd {
	m, cmd := a.Update(msg)
	*a = m.(App)
	return cmd
}
func TestHeadlessProgram(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	options := []tea.ProgramOption{tea.WithContext(ctx), tea.WithInput(strings.NewReader("q")), tea.WithOutput(io.Discard), tea.WithoutRenderer(), tea.WithoutSignalHandler()}
	if e := runProgram(options...); e != nil {
		t.Fatal(e)
	}
	cancel()
	if e := runProgram(tea.WithContext(ctx), tea.WithInput(nil), tea.WithoutRenderer(), tea.WithoutSignalHandler()); !errors.Is(e, tea.ErrProgramKilled) {
		t.Fatal(e)
	}
}
func TestAppScanMessages(t *testing.T) {
	root := t.TempDir()
	if e := os.Mkdir(filepath.Join(root, "author"), 0700); e != nil {
		t.Fatal(e)
	}
	a := NewApp()
	defer func() { a.cancel() }()
	send(&a, models.MenuSelectMsg{Action: "calibre-cleanup"})
	init := send(&a, models.DirectorySelectMsg{Path: root})
	if a.state != StateCalibre || !strings.Contains(a.View(), "Scanning") {
		t.Fatal(a.View())
	}
	var start models.CalibreScanMsg
	for _, cmd := range init().(tea.BatchMsg) {
		if m, ok := cmd().(models.CalibreScanMsg); ok {
			start = m
		}
	}
	if start.LibraryPath != root || start.RunID != a.runID {
		t.Fatal(start)
	}
	if send(&a, models.CalibreScanMsg{RunID: start.RunID + 1}) != nil {
		t.Fatal("stale scan accepted")
	}
	batch := send(&a, start)().(tea.BatchMsg)
	if len(batch) != 2 || send(&a, start) != nil {
		t.Fatal("scan subscription")
	}
	// The mailbox holds one progress notification. Finish the producer before reading it.
	done := batch[1]().(models.CalibreScanCompleteMsg)
	update := batch[0]().(models.CalibreScanProgressMsg)
	if update.Author != "author" || done.Result.TotalAuthors != 1 {
		t.Fatal(update, done)
	}
	if next := send(&a, update); next == nil || next() != nil {
		t.Fatal("channel did not close")
	}
	send(&a, done)
	if a.running || a.scanCh != nil || !strings.Contains(a.View(), "Empty author folders") {
		t.Fatal(a.View())
	}
	if send(&a, update) != nil || send(&a, done) != nil {
		t.Fatal("late messages accepted")
	}
	send(&a, models.BackToMenuMsg{})
	if a.state != StateMenu {
		t.Fatal(a.state)
	}
}
func TestActiveRunLifecycle(t *testing.T) {
	a := NewApp()
	defer func() { a.cancel() }()
	send(&a, models.MenuSelectMsg{Action: "settings"})
	send(&a, tea.WindowSizeMsg{Width: 100, Height: 42})
	if !strings.Contains(a.View(), "Batch jobs") {
		t.Fatal(a.View())
	}
	send(&a, models.BackToMenuMsg{})
	if a.state != StateMenu {
		t.Fatal(a.state)
	}
	a.begin()
	if send(&a, models.OperationCancelMsg{RunID: a.runID + 1}) != nil || a.ctx.Err() != nil {
		t.Fatal("stale cancellation")
	}
	send(&a, models.ProgressUpdateMsg{RunID: a.runID, Current: 1, Total: 2})
	send(&a, models.OperationCancelMsg{RunID: a.runID})
	if !strings.Contains(a.View(), "Stopping") {
		t.Fatal(a.View())
	}
	send(&a, models.OperationDoneMsg{RunID: a.runID, Result: models.RepairOutcome{Result: &ebmlib.RepairResult{Error: context.Canceled}}})
	if a.state != StateReport || !strings.Contains(a.View(), "Repair Report") {
		t.Fatal(a.View())
	}
	send(&a, models.BackToMenuMsg{})
	if send(&a, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("q")}) == nil || a.ctx.Err() == nil {
		t.Fatal("quit")
	}
}
func TestDirectoryAdmission(t *testing.T) {
	dir := t.TempDir()
	a := NewApp()
	defer func() { a.cancel() }()
	if _, cmd := a.startBatchWithFiles(nil, "repair"); cmd != nil {
		t.Fatal("no selection")
	}
	for _, action := range []string{"batch-validate", "batch-repair"} {
		send(&a, models.MenuSelectMsg{Action: action})
		cmd := send(&a, models.FileSelectMsg{Path: dir})
		if a.state != StateProgress {
			t.Fatal(a.state)
		}
		batch := cmd().(tea.BatchMsg)
		done := batch[1]().(models.OperationDoneMsg)
		r := done.Result.(operations.BatchResult)
		if len(r.Failed) != 1 || !strings.Contains(r.Failed[0].Error.Error(), "no matching") {
			t.Fatal(r)
		}
		send(&a, done)
		if send(&a, models.ProgressUpdateMsg{RunID: a.runID}) != nil {
			t.Fatal("late progress accepted")
		}
		send(&a, models.BackToMenuMsg{})
	}
	legacy := filepath.Join(dir, "title_original.pdf")
	if e := os.WriteFile(legacy, []byte("legacy"), 0600); e != nil {
		t.Fatal(e)
	}
	var found string
	if files, err := collectBatchFiles(dir, func(_ int, path string) { found = path }); err != nil || found != legacy || len(files) != 1 {
		t.Fatal(found, err)
	}
	send(&a, models.MenuSelectMsg{Action: "batch-repair"})
	cmd := send(&a, models.DirectorySelectMsg{Path: dir})
	done := cmd().(tea.BatchMsg)[1]().(models.OperationDoneMsg)
	send(&a, done)
	if !strings.Contains(a.View(), "Skipped 1") {
		t.Fatal(a.View())
	}
	send(&a, models.ViewReportMsg{Result: done.Result})
	if !strings.Contains(a.View(), "Legacy backups skipped") {
		t.Fatal(a.View())
	}
	if data, e := os.ReadFile(legacy); e != nil || string(data) != "legacy" {
		t.Fatal(e)
	}
}
