package tui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/petergi/ebook-mechanic-cli/internal/operations"
	"github.com/petergi/ebook-mechanic-cli/internal/tui/models"
	"github.com/petergi/ebook-mechanic-lib/pkg/ebmlib"
)

// AppState represents the current state of the application
type AppState int

const (
	StateMenu AppState = iota
	StateBrowser
	StateSettings
	StateProgress
	StateReport
	StateCalibre
)

// App is the main TUI application coordinator
type App struct {
	state         AppState
	menuModel     models.MenuModel
	browserModel  models.BrowserModel
	settingsModel models.SettingsModel
	progressModel models.ProgressModel
	reportModel   models.ReportModel
	calibreModel  models.CalibreModel
	parent        context.Context
	runID         uint64
	running       bool
	stopping      bool
	ctx           context.Context
	cancel        context.CancelFunc
	selectedFile  string
	activeAction  string
	batchJobs     int
	aggressive    bool
	width         int
	height        int
	progressCh    <-chan operations.ProgressUpdate
	scanCh        <-chan models.CalibreScanProgressMsg
}

// NewApp creates a new TUI application
func NewApp() App {
	ctx, cancel := context.WithCancel(context.Background())

	return App{
		state:      StateMenu,
		menuModel:  models.NewMenuModel(),
		ctx:        ctx,
		parent:     context.Background(),
		cancel:     cancel,
		batchJobs:  operations.DefaultBatchConfig().NumWorkers,
		aggressive: false,
	}
}

// Init initializes the application
func (a App) Init() tea.Cmd {
	return a.menuModel.Init()
}

// Update handles messages and updates the application state
func (a App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	// Handle window size updates for all states
	if msg, ok := msg.(tea.WindowSizeMsg); ok {
		a.width = msg.Width
		a.height = msg.Height
	}

	switch a.state {
	case StateMenu:
		return a.updateMenu(msg)
	case StateBrowser:
		return a.updateBrowser(msg)
	case StateSettings:
		return a.updateSettings(msg)
	case StateProgress:
		return a.updateProgress(msg)
	case StateReport:
		return a.updateReport(msg)
	case StateCalibre:
		return a.updateCalibre(msg)
	}

	return a, nil
}

// View renders the current view based on state
func (a App) View() string {
	switch a.state {
	case StateMenu:
		return a.menuModel.View()
	case StateBrowser:
		return a.browserModel.View()
	case StateSettings:
		return a.settingsModel.View()
	case StateProgress:
		if a.stopping {
			return "Stopping… waiting for active files."
		}
		return a.progressModel.View()
	case StateReport:
		return a.reportModel.View()
	case StateCalibre:
		return a.calibreModel.View()
	}

	return "Unknown state"
}

// updateMenu handles menu state updates
func (a App) updateMenu(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd

	switch msg := msg.(type) {
	case models.MenuSelectMsg:
		a.activeAction = msg.Action
		switch msg.Action {
		case "validate":
			// Show file browser
			cwd, _ := os.Getwd()
			a.browserModel = models.NewBrowserModel(cwd, a.width, a.height)
			a.state = StateBrowser
			return a, a.browserModel.Init()

		case "repair":
			// Show file browser
			cwd, _ := os.Getwd()
			a.browserModel = models.NewBrowserModel(cwd, a.width, a.height)
			a.state = StateBrowser
			return a, a.browserModel.Init()

		case "multi-validate", "multi-repair":
			// Show multi-select browser
			cwd, _ := os.Getwd()
			a.browserModel = models.NewMultiSelectBrowserModel(cwd, a.width, a.height)
			a.state = StateBrowser
			return a, a.browserModel.Init()

		case "batch-validate", "batch-repair":
			// Show directory browser for batch
			cwd, _ := os.Getwd()
			a.browserModel = models.NewBatchBrowserModel(cwd, a.width, a.height)
			a.state = StateBrowser
			return a, a.browserModel.Init()

		case "calibre-cleanup":
			// Show directory browser for Calibre library
			cwd, _ := os.Getwd()
			a.browserModel = models.NewBatchBrowserModel(cwd, a.width, a.height)
			a.state = StateBrowser
			return a, a.browserModel.Init()

		case "settings":
			a.settingsModel = models.NewSettingsModel(a.batchJobs, a.aggressive, a.width, a.height)
			a.state = StateSettings
			return a, a.settingsModel.Init()

		case "quit":
			a.cancel()
			return a, tea.Quit
		}

	default:
		var m tea.Model
		m, cmd = a.menuModel.Update(msg)
		a.menuModel = m.(models.MenuModel)
		if m.(models.MenuModel).Quitting() {
			a.cancel()
			return a, tea.Quit
		}
	}

	return a, cmd
}

// updateSettings handles settings updates
func (a App) updateSettings(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd

	switch msg := msg.(type) {
	case models.SettingsSaveMsg:
		a.batchJobs = msg.Jobs
		a.aggressive = msg.Aggressive
		a.state = StateMenu
		return a, nil

	case models.BackToMenuMsg:
		a.state = StateMenu
		return a, nil

	default:
		var m tea.Model
		m, cmd = a.settingsModel.Update(msg)
		a.settingsModel = m.(models.SettingsModel)
	}

	return a, cmd
}

// updateBrowser handles browser state updates
func (a App) updateBrowser(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd

	switch msg := msg.(type) {
	case models.FileSelectMsg:
		// File selected, start operation
		a.selectedFile = msg.Path
		menuAction := a.activeAction

		switch menuAction {
		case "validate":
			return a.startValidation(msg.Path)
		case "repair":
			return a.startRepair(msg.Path)
		case "batch-validate":
			return a.startBatchDirectory(msg.Path, operations.OperationValidate)
		case "batch-repair":
			return a.startBatchDirectory(msg.Path, operations.OperationRepair)
		}

	case models.MultiFileSelectMsg:
		// Multiple files selected, start batch operation
		menuAction := a.activeAction
		switch menuAction {
		case "validate", "repair", "batch-validate", "batch-repair", "multi-validate", "multi-repair":
			return a.startBatchWithFiles(msg.Paths, menuAction)
		}

	case models.DirectorySelectMsg:
		menuAction := a.activeAction
		switch menuAction {
		case "batch-validate":
			return a.startBatchDirectory(msg.Path, operations.OperationValidate)
		case "batch-repair":
			return a.startBatchDirectory(msg.Path, operations.OperationRepair)
		case "calibre-cleanup":
			return a.startCalibreCleanup(msg.Path)
		}

	case models.BackToMenuMsg:
		a.state = StateMenu
		return a, nil

	default:
		var m tea.Model
		m, cmd = a.browserModel.Update(msg)
		a.browserModel = m.(models.BrowserModel)
	}

	return a, cmd
}

// updateProgress handles progress state updates
func (a App) updateProgress(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd

	switch msg := msg.(type) {
	case models.OperationDoneMsg:
		if msg.RunID != a.runID {
			return a, nil
		}
		a.running = false
		a.stopping = false
		a.cancel()
		a.progressCh = nil
		// Operation complete, show report
		switch result := msg.Result.(type) {
		case *ebmlib.ValidationReport:
			a.reportModel = models.NewReportModel(result, a.width, a.height)
			a.state = StateReport
			return a, a.reportModel.Init()

		case models.RepairOutcome:
			a.reportModel = models.NewRepairReportModelWithValidation(result.Result, result.Report, a.width, a.height)
			a.state = StateReport
			return a, a.reportModel.Init()

		case *ebmlib.RepairResult:
			a.reportModel = models.NewRepairReportModel(result, a.width, a.height)
			a.state = StateReport
			return a, a.reportModel.Init()

		case operations.BatchResult:
			var m tea.Model
			m, cmd = a.progressModel.Update(msg)
			a.progressModel = m.(models.ProgressModel)
			return a, cmd
		}

	case models.ProgressUpdateMsg:
		if msg.RunID != a.runID || a.runID > 0 && !a.running {
			return a, nil
		}
		var m tea.Model
		m, cmd = a.progressModel.Update(msg)
		a.progressModel = m.(models.ProgressModel)
		// Continue streaming if we have a channel
		if a.progressCh != nil {
			return a, tea.Batch(cmd, batchProgressCmd(a.progressCh, a.runID))
		}
		return a, cmd

	case models.ViewReportMsg:
		switch result := msg.Result.(type) {
		case operations.BatchResult:
			a.reportModel = models.NewBatchReportModel(&result, a.width, a.height)
			a.state = StateReport
			return a, a.reportModel.Init()
		}

	case models.OperationCancelMsg:
		if msg.RunID != a.runID {
			return a, nil
		}
		a.cancel()
		if a.running {
			a.stopping = true
			return a, nil
		}
		a.state = StateMenu
		return a, nil

	case models.BackToMenuMsg:
		a.state = StateMenu
		return a, nil

	default:
		var m tea.Model
		m, cmd = a.progressModel.Update(msg)
		a.progressModel = m.(models.ProgressModel)
	}

	return a, cmd
}

func (a *App) begin() {
	a.cancel()
	a.ctx, a.cancel = context.WithCancel(a.parent)
	a.runID++
	a.running = true
	a.stopping = false
	a.progressCh = nil
	a.state = StateProgress
}

func (a App) startBatchDirectory(path string, op operations.OperationType) (tea.Model, tea.Cmd) {
	return a.batch(path, nil, op)
}
func (a App) startBatchWithFiles(files []string, action string) (tea.Model, tea.Cmd) {
	if len(files) == 0 {
		return a, nil
	}
	op := operations.OperationValidate
	if strings.HasSuffix(action, "repair") {
		op = operations.OperationRepair
	}
	return a.batch("", append([]string(nil), files...), op)
}
func (a App) batch(path string, files []string, op operations.OperationType) (tea.Model, tea.Cmd) {
	a.begin()
	cfg := operations.DefaultBatchConfig()
	cfg.NumWorkers = a.batchJobs
	cfg.Aggressive = a.aggressive
	title := "Batch Validation"
	if op == operations.OperationRepair {
		title = "Batch Repair"
		cfg.Timeout = time.Minute
	}
	label := path
	if label == "" {
		label = fmt.Sprintf("%d files", len(files))
	}
	a.progressModel = models.NewProgressModel(title, label, len(files), a.width, a.height)
	a.progressModel.RunID = a.runID
	bp := operations.NewBatchProcessor(a.ctx, cfg)
	a.progressCh = bp.ProgressChannel()
	run := func() tea.Msg {
		start := time.Now()
		var err error
		var skipped []string
		if path != "" {
			files, err = operations.Discover(a.ctx, path, operations.FindFilesOptions{Recursive: true, MaxDepth: -1, Repair: op == operations.OperationRepair, Warn: func(p string) { skipped = append(skipped, p) }})
			if err == nil && len(files) == 0 {
				err = fmt.Errorf("no matching books")
			}
		}
		results := bp.Execute(files, op)
		if err != nil {
			results = []operations.Result{{FilePath: path, Error: fmt.Errorf("scan incomplete: %w", err)}}
		}
		summary := operations.AggregateResults(results, time.Since(start), op)
		summary.SkippedBackups = skipped
		summary.Options = operations.BatchOptions{NumWorkers: min(cfg.NumWorkers, len(files)), Aggressive: cfg.Aggressive}
		return models.OperationDoneMsg{RunID: a.runID, Result: summary}
	}
	return a, tea.Batch(a.progressModel.Init(), run, batchProgressCmd(a.progressCh, a.runID))
}

func collectBatchFiles(path string, onFound func(int, string)) ([]string, error) {
	files, err := operations.Discover(context.Background(), path, operations.FindFilesOptions{Recursive: true, MaxDepth: -1})
	if onFound != nil {
		for i, file := range files {
			onFound(i+1, file)
		}
	}
	return files, err
}

func isEbookFile(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	return ext == ".epub" || ext == ".pdf"
}

// updateReport handles report state updates
func (a App) updateReport(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd

	switch msg.(type) {
	case models.BackToMenuMsg:
		a.state = StateMenu
		return a, nil

	default:
		var m tea.Model
		m, cmd = a.reportModel.Update(msg)
		a.reportModel = m.(models.ReportModel)
	}

	return a, cmd
}

func waitScan(ch <-chan models.CalibreScanProgressMsg) tea.Cmd {
	return func() tea.Msg {
		m, ok := <-ch
		if !ok {
			return nil
		}
		return m
	}
}
func (a App) updateCalibre(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch m := msg.(type) {
	case models.BackToMenuMsg:
		a.cancel()
		a.running = false
		a.state = StateMenu
		return a, nil
	case models.CalibreScanMsg:
		if m.RunID != a.runID || !a.running || a.scanCh != nil {
			return a, nil
		}
		ch := make(chan models.CalibreScanProgressMsg, 1)
		a.scanCh = ch
		return a, tea.Batch(waitScan(ch), func() tea.Msg {
			defer close(ch)
			r := operations.ScanCalibre(a.ctx, m.LibraryPath, func(current, total int, author string) {
				select {
				case ch <- models.CalibreScanProgressMsg{RunID: a.runID, Current: current, Total: total, Author: author}:
				default:
				}
			})
			return models.CalibreScanCompleteMsg{RunID: a.runID, Result: r}
		})
	case models.CalibreScanCompleteMsg:
		if m.RunID != a.runID || !a.running {
			return a, nil
		}
		a.cancel()
		a.running = false
		a.scanCh = nil
	case models.CalibreScanProgressMsg:
		if m.RunID != a.runID || !a.running || a.scanCh == nil {
			return a, nil
		}
		model, _ := a.calibreModel.Update(m)
		a.calibreModel = model.(models.CalibreModel)
		return a, waitScan(a.scanCh)
	}
	model, cmd := a.calibreModel.Update(msg)
	a.calibreModel = model.(models.CalibreModel)
	return a, cmd
}

func (a App) startCalibreCleanup(path string) (tea.Model, tea.Cmd) {
	a.begin()
	a.scanCh = nil
	a.calibreModel = models.NewCalibreModel(path, a.width, a.height)
	a.calibreModel.RunID = a.runID
	a.state = StateCalibre
	return a, a.calibreModel.Init()
}

// startValidation starts a validation operation
func (a App) startValidation(filePath string) (tea.Model, tea.Cmd) {
	a.progressModel = models.NewProgressModel("Validating", filePath, 1, a.width, a.height)
	a.begin()
	a.progressModel.RunID = a.runID

	// Start validation in background
	return a, tea.Batch(
		a.progressModel.Init(),
		func() tea.Msg {
			ctx, cancel := context.WithTimeout(a.ctx, 30*time.Second)
			defer cancel()
			validator := operations.NewValidateOperation(ctx)
			report, err := validator.Execute(filePath)

			if err != nil {
				// Create error report
				report = &ebmlib.ValidationReport{
					FilePath: filePath,
					IsValid:  false,
					Errors: []ebmlib.ValidationError{
						{
							Code:     "SYSTEM_ERROR",
							Message:  err.Error(),
							Severity: ebmlib.SeverityError,
						},
					},
				}
			}

			return models.OperationDoneMsg{RunID: a.runID, Result: report}
		},
	)
}

// startRepair starts a repair operation
func (a App) startRepair(filePath string) (tea.Model, tea.Cmd) {
	a.progressModel = models.NewProgressModel("Repairing", filePath, 1, a.width, a.height)
	a.begin()
	a.progressModel.RunID = a.runID

	// Start repair in background
	return a, tea.Batch(
		a.progressModel.Init(),
		func() tea.Msg {
			ctx, cancel := context.WithTimeout(a.ctx, time.Minute)
			defer cancel()
			repairer := operations.NewRepairOperation(ctx).WithAggressive(a.aggressive)
			mode := operations.RepairSaveModeBackupOriginal

			result, _, err := repairer.ExecuteWithSaveMode(filePath, mode, "")

			if err != nil {
				if result == nil {
					result = &ebmlib.RepairResult{}
				}
				result.Error = err
				result.Success = false
			}
			return models.OperationDoneMsg{RunID: a.runID, Result: models.RepairOutcome{Result: result, Report: result.Report}}
		},
	)
}

// Run starts the TUI application
func Run() error { return runProgram(tea.WithAltScreen()) }

func runProgram(options ...tea.ProgramOption) error {
	app := NewApp()
	parent, cancel := context.WithCancel(context.Background())
	defer cancel()
	app.parent = parent
	p := tea.NewProgram(app, options...)

	if _, err := p.Run(); err != nil {
		return fmt.Errorf("error running program: %w", err)
	}

	return nil
}

func batchProgressCmd(ch <-chan operations.ProgressUpdate, id uint64) tea.Cmd {
	return func() tea.Msg {
		update, ok := <-ch
		if !ok {
			return nil
		}
		m := models.ConvertBatchProgress(update)
		m.RunID = id
		return m
	}
}
