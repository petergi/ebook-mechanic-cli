package tui

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/petergi/ebook-mechanic-cli/internal/operations"
	"github.com/petergi/ebook-mechanic-cli/internal/tui/models"
	"github.com/petergi/ebook-mechanic-lib/pkg/ebmlib"
)

func TestNewApp_InitialState(t *testing.T) {
	app := NewApp()

	if app.state != StateMenu {
		t.Errorf("expected initial state to be StateMenu, got %v", app.state)
	}

	if app.ctx == nil {
		t.Fatal("expected context to be initialized")
	}

	if app.cancel == nil {
		t.Fatal("expected cancel function to be initialized")
	}
}

func TestAppInit(t *testing.T) {
	app := NewApp()

	if cmd := app.Init(); cmd != nil {
		t.Error("expected Init to return nil command")
	}
}

func TestAppView_UnknownState(t *testing.T) {
	app := NewApp()
	app.state = AppState(99)

	if app.View() != "Unknown state" {
		t.Error("expected unknown state view")
	}
}

func TestAppUpdate_UnknownState(t *testing.T) {
	app := NewApp()
	app.state = AppState(99)

	model, cmd := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}})
	updated := model.(App)

	if updated.state != AppState(99) {
		t.Errorf("expected state to remain unknown, got %v", updated.state)
	}

	if cmd != nil {
		t.Error("expected no command for unknown state")
	}
}

func TestAppView_AllStates(t *testing.T) {
	app := NewApp()

	menuView := app.View()
	if !strings.Contains(menuView, "Ebook Mechanic") {
		t.Error("expected menu view to include title")
	}

	tempDir := t.TempDir()
	app.browserModel = models.NewBrowserModel(tempDir, 80, 24)
	app.state = StateBrowser
	if !strings.Contains(app.View(), "File Browser") {
		t.Error("expected browser view to include title")
	}

	app.progressModel = models.NewProgressModel("Validating", "file.epub", 1, 80, 24)
	app.state = StateProgress
	if !strings.Contains(app.View(), "Validating") {
		t.Error("expected progress view to include operation name")
	}

	app.reportModel = models.NewReportModel(&ebmlib.ValidationReport{FilePath: "file.epub"}, 80, 24)
	app.state = StateReport
	if !strings.Contains(app.View(), "Validation Report") {
		t.Error("expected report view to include title")
	}
}

func TestAppUpdateMenu_SelectActions(t *testing.T) {
	tests := []struct {
		name   string
		action string
		state  AppState
	}{
		{"validate", "validate", StateBrowser},
		{"repair", "repair", StateBrowser},
		{"batch-validate", "batch-validate", StateBrowser},
		{"batch-repair", "batch-repair", StateBrowser},
		{"settings", "settings", StateSettings},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			app := NewApp()
			model, cmd := app.Update(models.MenuSelectMsg{Action: tt.action})
			updated := model.(App)

			if updated.state != tt.state {
				t.Errorf("expected state to be %v, got %v", tt.state, updated.state)
			}

			if cmd != nil {
				t.Error("expected no command from browser init")
			}
		})
	}
}

func TestAppUpdateMenu_Quit(t *testing.T) {
	app := NewApp()
	_, cmd := app.Update(models.MenuSelectMsg{Action: "quit"})

	if cmd == nil {
		t.Fatal("expected quit command")
	}

	msg := cmd()
	if _, ok := msg.(tea.QuitMsg); !ok {
		t.Fatalf("expected QuitMsg, got %T", msg)
	}
}

func TestAppUpdateMenu_DelegatesToMenuModel(t *testing.T) {
	app := NewApp()
	model, cmd := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	updated := model.(App)

	if updated.state != StateMenu {
		t.Errorf("expected state to remain StateMenu, got %v", updated.state)
	}

	if cmd != nil {
		t.Error("expected no command from menu update")
	}
}

func TestAppUpdateBrowser_BackToMenu(t *testing.T) {
	app := NewApp()
	app.state = StateBrowser

	model, _ := app.Update(models.BackToMenuMsg{})
	updated := model.(App)

	if updated.state != StateMenu {
		t.Errorf("expected state to be StateMenu, got %v", updated.state)
	}
}

func TestAppUpdateBrowser_DelegatesToBrowserModel(t *testing.T) {
	app := NewApp()
	app.state = StateBrowser
	app.browserModel = models.NewBrowserModel(t.TempDir(), 80, 24)

	model, cmd := app.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	updated := model.(App)

	if updated.state != StateBrowser {
		t.Errorf("expected state to remain StateBrowser, got %v", updated.state)
	}

	if cmd != nil {
		t.Error("expected no command from browser update")
	}
}

func TestAppUpdateSettings_Save(t *testing.T) {
	app := NewApp()
	app.state = StateSettings
	app.settingsModel = models.NewSettingsModel(2, true, 80, 24)

	model, _ := app.Update(models.SettingsSaveMsg{
		Jobs:       6,
		Aggressive: true,
	})
	updated := model.(App)

	if updated.state != StateMenu {
		t.Errorf("expected state to be StateMenu, got %v", updated.state)
	}
	if updated.batchJobs != 6 {
		t.Errorf("expected batch jobs 6, got %d", updated.batchJobs)
	}
	if !updated.aggressive {
		t.Error("expected aggressive repair enabled")
	}
}

func TestAppUpdateBrowser_StartValidation(t *testing.T) {
	app := NewApp()
	app.state = StateBrowser
	app.activeAction = "validate"

	model, cmd := app.Update(models.FileSelectMsg{Path: "book.txt"})
	updated := model.(App)

	if updated.state != StateProgress {
		t.Errorf("expected state to be StateProgress, got %v", updated.state)
	}

	doneMsg := extractOperationDoneMsg(t, cmd)
	report, ok := doneMsg.Result.(*ebmlib.ValidationReport)
	if !ok {
		t.Fatalf("expected ValidationReport, got %T", doneMsg.Result)
	}

	if report.IsValid {
		t.Error("expected report to be invalid for unsupported file type")
	}

	if report.FilePath != "book.txt" {
		t.Errorf("expected report filepath to be book.txt, got %s", report.FilePath)
	}

	if len(report.Errors) == 0 {
		t.Fatal("expected errors in validation report")
	}

	if report.Errors[0].Code != "SYSTEM_ERROR" {
		t.Errorf("expected SYSTEM_ERROR code, got %s", report.Errors[0].Code)
	}
}

func TestAppUpdateBrowser_StartRepair(t *testing.T) {
	app := NewApp()
	app.state = StateBrowser
	app.activeAction = "repair"

	model, cmd := app.Update(models.FileSelectMsg{Path: "book.txt"})
	updated := model.(App)

	if updated.state != StateProgress {
		t.Errorf("expected state to be StateProgress, got %v", updated.state)
	}

	doneMsg := extractOperationDoneMsg(t, cmd)
	outcome, ok := doneMsg.Result.(models.RepairOutcome)
	if !ok {
		t.Fatalf("expected RepairOutcome, got %T", doneMsg.Result)
	}

	if outcome.Result.Success {
		t.Error("expected repair result to be unsuccessful for unsupported file type")
	}

	if outcome.Result.Error == nil {
		t.Fatal("expected repair result to contain error")
	}
}

type batchTestLoop struct {
	app    App
	target string
	result *operations.BatchResult
}

func (m *batchTestLoop) Init() tea.Cmd {
	if m.app.activeAction == "repair" {
		return func() tea.Msg { return models.FileSelectMsg{Path: m.target} }
	}
	return func() tea.Msg { return models.DirectorySelectMsg{Path: m.target} }
}
func (m *batchTestLoop) View() string { return "" }
func (m *batchTestLoop) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if done, ok := msg.(models.OperationDoneMsg); ok {
		if r, ok := done.Result.(operations.BatchResult); ok {
			m.result = &r
		}
		return m, tea.Quit
	}
	a, c := m.app.Update(msg)
	m.app = a.(App)
	return m, c
}
func TestAppUpdateBrowser_StartBatch(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	folder := t.TempDir()
	data := []byte("not an EPUB")
	file := filepath.Join(folder, "book.epub")
	if err := os.WriteFile(file, data, 0600); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{file, folder} {
		m := &batchTestLoop{app: NewApp(), target: target}
		m.app.state = StateBrowser
		m.app.activeAction = "batch-validate"
		m.app.width = 80
		m.app.height = 24
		p := tea.NewProgram(m, tea.WithContext(ctx), tea.WithInput(nil), tea.WithoutRenderer(), tea.WithoutSignalHandler())
		_, err := p.Run()
		m.app.cancel()
		if err != nil || m.result == nil || m.result.Total != 1 || len(m.result.Invalid) != 1 {
			t.Fatalf("err=%v, result=%+v", err, m.result)
		}
	}
}

func TestAppUpdateProgress_ValidationDone(t *testing.T) {
	app := NewApp()
	app.state = StateProgress

	report := &ebmlib.ValidationReport{
		FilePath: "book.epub",
		IsValid:  true,
	}

	model, _ := app.Update(models.OperationDoneMsg{Result: report})
	updated := model.(App)

	if updated.state != StateReport {
		t.Errorf("expected state to be StateReport, got %v", updated.state)
	}

	if !strings.Contains(updated.View(), "Validation Report") {
		t.Error("expected report view to contain validation report title")
	}
}

func TestAppUpdateProgress_RepairDone(t *testing.T) {
	app := NewApp()
	app.state = StateProgress

	result := &ebmlib.RepairResult{Success: true}

	model, _ := app.Update(models.OperationDoneMsg{Result: result})
	updated := model.(App)

	if updated.state != StateReport {
		t.Errorf("expected state to be StateReport, got %v", updated.state)
	}

	if !strings.Contains(updated.View(), "Repair Report") {
		t.Error("expected report view to contain repair report title")
	}
}

func TestAppUpdateProgress_Cancel(t *testing.T) {
	app := NewApp()
	app.state = StateProgress

	model, _ := app.Update(models.OperationCancelMsg{})
	updated := model.(App)

	if updated.state != StateMenu {
		t.Errorf("expected state to be StateMenu, got %v", updated.state)
	}

	select {
	case <-updated.ctx.Done():
		// ok
	default:
		t.Error("expected context to be canceled")
	}
}

func TestAppUpdateProgress_BackToMenu(t *testing.T) {
	app := NewApp()
	app.state = StateProgress

	model, _ := app.Update(models.BackToMenuMsg{})
	updated := model.(App)

	if updated.state != StateMenu {
		t.Errorf("expected state to be StateMenu, got %v", updated.state)
	}
}

func TestAppUpdateProgress_DelegatesToProgressModel(t *testing.T) {
	app := NewApp()
	app.state = StateProgress
	app.progressModel = models.NewProgressModel("Validating", "file.epub", 1, 80, 24)

	model, cmd := app.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	updated := model.(App)

	if updated.state != StateProgress {
		t.Errorf("expected state to remain StateProgress, got %v", updated.state)
	}

	if cmd != nil {
		t.Error("expected no command from progress update")
	}
}

func TestAppUpdateReport_BackToMenu(t *testing.T) {
	app := NewApp()
	app.state = StateReport
	app.reportModel = models.NewReportModel(&ebmlib.ValidationReport{FilePath: "book.epub"}, 80, 24)

	model, _ := app.Update(models.BackToMenuMsg{})
	updated := model.(App)

	if updated.state != StateMenu {
		t.Errorf("expected state to be StateMenu, got %v", updated.state)
	}
}

func TestAppUpdateReport_DelegatesToReportModel(t *testing.T) {
	app := NewApp()
	app.state = StateReport
	app.reportModel = models.NewReportModel(&ebmlib.ValidationReport{FilePath: "book.epub"}, 80, 24)

	model, cmd := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'1'}})
	updated := model.(App)

	if updated.state != StateReport {
		t.Errorf("expected state to remain StateReport, got %v", updated.state)
	}

	if cmd != nil {
		t.Error("expected no command from report update")
	}
}
func extractOperationDoneMsg(t *testing.T, cmd tea.Cmd) models.OperationDoneMsg {
	t.Helper()

	if cmd == nil {
		t.Fatal("expected command to be non-nil")
	}

	msg := cmd()
	return extractOperationDoneFromMsg(t, msg)
}

func extractOperationDoneFromMsg(t *testing.T, msg tea.Msg) models.OperationDoneMsg {
	t.Helper()

	switch m := msg.(type) {
	case models.OperationDoneMsg:
		return m
	case tea.BatchMsg:
		for _, cmd := range m {
			if cmd == nil {
				continue
			}
			sub := cmd()
			if sub == nil {
				continue
			}
			switch subMsg := sub.(type) {
			case models.OperationDoneMsg:
				return subMsg
			case tea.BatchMsg:
				return extractOperationDoneFromMsg(t, subMsg)
			}
		}
	}

	t.Fatalf("expected OperationDoneMsg, got %T", msg)
	return models.OperationDoneMsg{}
}

func TestCollectBatchFiles(t *testing.T) {
	tmpDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(tmpDir, "1.epub"), []byte("t"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmpDir, "2.pdf"), []byte("t"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmpDir, "skip.txt"), []byte("t"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(tmpDir, ".hidden"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmpDir, ".hidden", "3.epub"), []byte("t"), 0644); err != nil {
		t.Fatal(err)
	}

	files, err := collectBatchFiles(tmpDir, nil)
	if err != nil {
		t.Fatalf("collectBatchFiles failed: %v", err)
	}

	if len(files) != 2 {
		t.Errorf("Expected 2 files, got %d: %v", len(files), files)
	}
}

func TestApp_startBatchWithFiles(t *testing.T) {
	app := NewApp()
	files := []string{"1.epub", "2.epub"}

	t.Run("validate", func(t *testing.T) {
		model, cmd := app.startBatchWithFiles(files, "validate")
		updated := model.(App)
		if updated.state != StateProgress {
			t.Error("Expected StateProgress")
		}
		if cmd == nil {
			t.Error("Expected command")
		}
	})

	t.Run("repair", func(t *testing.T) {
		model, _ := app.startBatchWithFiles(files, "repair")
		updated := model.(App)
		if !strings.Contains(updated.progressModel.View(), "Repair") {
			t.Error("Expected repair in progress view")
		}
	})
}

func TestAppUpdateMenu_MultiSelectActions(t *testing.T) {
	tests := []struct {
		name   string
		action string
		state  AppState
	}{
		{"multi-validate", "multi-validate", StateBrowser},
		{"multi-repair", "multi-repair", StateBrowser},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			app := NewApp()
			model, _ := app.Update(models.MenuSelectMsg{Action: tt.action})
			updated := model.(App)

			if updated.state != tt.state {
				t.Errorf("expected state to be %v, got %v", tt.state, updated.state)
			}
			if updated.state == StateBrowser && updated.browserModel.SelectedPath() == "" {
				// Check that selected path is empty (or whatever is expected)
				// but don't leave empty if block
				t.Log("Selected path is empty as expected")
			}
		})
	}
}

func TestAppUpdateBrowser_MultiFileSelect(t *testing.T) {
	app := NewApp()
	app.state = StateBrowser
	app.activeAction = "multi-validate"

	msg := models.MultiFileSelectMsg{
		Paths: []string{"1.epub", "2.epub"},
	}

	model, _ := app.Update(msg)
	updated := model.(App)

	if updated.state != StateProgress {
		t.Errorf("expected state to be StateProgress, got %v", updated.state)
	}
}

func TestAppUpdateProgress_Streaming(t *testing.T) {
	app := NewApp()
	app.state = StateProgress
	app.progressCh = make(chan operations.ProgressUpdate, 1)

	msg := models.ProgressUpdateMsg{
		Current: 1,
		Total:   2,
	}

	model, cmd := app.Update(msg)
	updated := model.(App)

	if updated.state != StateProgress {
		t.Error("Expected to stay in StateProgress")
	}
	if cmd == nil {
		t.Error("Expected continuation command for streaming")
	}
}

func TestAppUpdateProgress_ViewReport(t *testing.T) {
	app := NewApp()
	app.state = StateProgress

	result := operations.BatchResult{Total: 1}
	msg := models.ViewReportMsg{Result: result}

	model, _ := app.Update(msg)
	updated := model.(App)

	if updated.state != StateReport {
		t.Errorf("Expected StateReport, got %v", updated.state)
	}
}

func TestBatchProgressCmd(t *testing.T) {
	ch := make(chan operations.ProgressUpdate, 1)
	ch <- operations.ProgressUpdate{Completed: 1, Total: 1}

	cmd := batchProgressCmd(ch, 0)
	msg := cmd()

	updateMsg, ok := msg.(models.ProgressUpdateMsg)
	if !ok {
		t.Fatalf("Expected ProgressUpdateMsg, got %T", msg)
	}
	if updateMsg.Current != 1 {
		t.Errorf("Expected current 1, got %d", updateMsg.Current)
	}

	close(ch)
	msg = cmd()
	if msg != nil {
		t.Error("Expected nil msg for closed channel")
	}
}

func TestIsEbookFile(t *testing.T) {
	tests := []struct {
		path     string
		expected bool
	}{
		{"test.epub", true},
		{"TEST.EPUB", true},
		{"test.pdf", true},
		{"test.txt", false},
		{"noext", false},
	}

	for _, tt := range tests {
		got := isEbookFile(tt.path)
		if got != tt.expected {
			t.Errorf("isEbookFile(%q) = %v, want %v", tt.path, got, tt.expected)
		}
	}
}

func TestTUIVerifiedRepair(t *testing.T) {
	for _, action := range []string{"repair", "batch-repair"} {
		dir := t.TempDir()
		name := filepath.Join(dir, "book.pdf")
		data, err := os.ReadFile("../operations/testdata/no_eof.pdf")
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(name, data, 0600); err != nil {
			t.Fatal(err)
		}
		m := &batchTestLoop{app: NewApp(), target: dir}
		if action == "repair" {
			m.target = name
		}
		m.app.state = StateBrowser
		m.app.activeAction = action
		m.app.width = 80
		m.app.height = 24
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		_, err = tea.NewProgram(m, tea.WithContext(ctx), tea.WithInput(nil), tea.WithoutRenderer(), tea.WithoutSignalHandler()).Run()
		cancel()
		m.app.cancel()
		if err != nil {
			t.Fatal(err)
		}
		verifyFixture(t, name, data)
	}
}

func verifyFixture(t *testing.T, name string, orig []byte) bool {
	t.Helper()
	_, checked := reflect.TypeOf(ebmlib.RepairOptions{}).MethodByName("RepairTo")
	enabled := checked && runtime.GOOS == "darwin"
	data, err := os.ReadFile(name)
	if err != nil || bytes.Equal(data, orig) == enabled {
		t.Fatalf("enabled=%t: unexpected book, %v", enabled, err)
	}
	backups, err := filepath.Glob(filepath.Join(filepath.Dir(name), ".ebm", "backups", "*", "book.pdf"))
	if enabled {
		if err != nil || len(backups) != 1 {
			t.Fatal(backups, err)
		}
		b, e := os.ReadFile(backups[0])
		if e != nil || !bytes.Equal(b, orig) {
			t.Fatal("wrong backup")
		}
	}
	return enabled
}

func TestFreshRunAfterCancellation(t *testing.T) {
	a := NewApp()
	a.begin()
	id := a.runID
	updated, _ := a.Update(models.OperationCancelMsg{RunID: id})
	a = updated.(App)
	if a.ctx.Err() == nil || !a.stopping || a.state != StateProgress {
		t.Fatal("returned before join")
	}
	updated, _ = a.Update(models.OperationDoneMsg{RunID: id, Result: operations.BatchResult{Total: 1}})
	a = updated.(App)
	a.begin()
	defer a.cancel()
	updated, _ = a.Update(models.OperationDoneMsg{RunID: id, Result: &ebmlib.ValidationReport{IsValid: true}})
	a = updated.(App)
	if a.ctx.Err() != nil || a.state != StateProgress || !a.running {
		t.Fatal("stale result poisoned the next operation")
	}
}

func TestCalibreRescanIgnoresOldResult(t *testing.T) {
	dir := t.TempDir()
	m, _ := NewApp().startCalibreCleanup(dir)
	a := m.(App)
	id := a.runID
	m, _ = a.Update(models.BackToMenuMsg{})
	a = m.(App)
	m, _ = a.startCalibreCleanup(dir)
	a = m.(App)
	defer a.cancel()
	m, _ = a.Update(models.CalibreScanCompleteMsg{RunID: id, Result: &models.CalibreScanResult{LibraryPath: dir}})
	if m.(App).calibreModel.GetScanResult() != nil {
		t.Fatal("accepted stale scan of the same path")
	}
}
