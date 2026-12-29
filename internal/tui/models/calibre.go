package models

import (
	"context"
	"fmt"
	"github.com/petergi/ebook-mechanic-cli/internal/operations"
	"github.com/petergi/ebook-mechanic-cli/internal/report"
	"path/filepath"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/petergi/ebook-mechanic-cli/internal/tui/styles"
)

type CalibreBook = operations.CalibreBook
type CalibreAuthor = operations.CalibreAuthor
type CalibreScanResult = operations.CalibreScanResult

// CalibreModel handles the Calibre library inspection workflow
type CalibreModel struct {
	RunID          uint64
	saveStatus     string
	libraryPath    string
	state          calibreState
	scanResult     *CalibreScanResult
	selectedFilter int // 0: without files, 1: without metadata
	viewportTop    int
	viewportSize   int
	width          int
	height         int
	spinner        int
	scanning       bool
	scanProgress   int
	scanTotal      int
	currentAuthor  string
}

type calibreState int

const (
	calibreStateScanning calibreState = iota
	calibreStateResults
)

// CalibreScanMsg signals that a Calibre library scan should start
type CalibreScanMsg struct {
	RunID       uint64
	LibraryPath string
}

// CalibreScanProgressMsg reports scan progress
type CalibreScanProgressMsg struct {
	RunID   uint64
	Current int
	Total   int
	Author  string
}

// CalibreScanCompleteMsg signals scan completion
type CalibreScanCompleteMsg struct {
	RunID  uint64
	Result *CalibreScanResult
}

// NewCalibreModel creates a new Calibre library inspection model
func NewCalibreModel(libraryPath string, width, height int) CalibreModel {
	if width == 0 {
		width = 80
	}
	if height == 0 {
		height = 24
	}

	return CalibreModel{
		libraryPath:  libraryPath,
		state:        calibreStateScanning,
		viewportSize: max(1, height-20),
		width:        width,
		height:       height,
		scanning:     true,
	}
}

// Init initializes the model
func (m CalibreModel) Init() tea.Cmd {
	return tea.Batch(
		m.tick(),
		m.startScan(),
	)
}

func (m CalibreModel) tick() tea.Cmd {
	return tea.Tick(100*time.Millisecond, func(t time.Time) tea.Msg {
		return TickMsg{}
	})
}

func (m CalibreModel) startScan() tea.Cmd {
	return func() tea.Msg {
		return CalibreScanMsg{RunID: m.RunID, LibraryPath: m.libraryPath}
	}
}

// Update handles messages and updates the model state
func (m CalibreModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.viewportSize = max(1, msg.Height-20)
		m.viewportTop = min(m.viewportTop, max(0, m.itemCount()-m.viewportSize))
		styles.AdaptToTerminal(m.width, m.height)
		return m, nil

	case TickMsg:
		if m.scanning {
			m.spinner = (m.spinner + 1) % len(styles.IconSpinner)
			return m, m.tick()
		}
		return m, nil

	case ReportSaveMsg:
		if msg.Error != nil {
			m.saveStatus = msg.Error.Error()
		} else {
			m.saveStatus = "Saved " + msg.Path
		}
		return m, nil
	case CalibreScanProgressMsg:
		if msg.RunID != m.RunID || !m.scanning {
			return m, nil
		}
		m.scanProgress = msg.Current
		m.scanTotal = msg.Total
		m.currentAuthor = msg.Author
		return m, nil

	case CalibreScanCompleteMsg:
		if msg.RunID != m.RunID || msg.Result == nil || msg.Result.LibraryPath != m.libraryPath || !m.scanning {
			return m, nil
		}
		m.scanning = false
		m.scanResult = msg.Result
		m.state = calibreStateResults
		return m, nil

	case tea.KeyMsg:
		switch m.state {
		case calibreStateResults:
			return m.handleResultsKeys(msg)
		default:
			// During scanning, only allow cancel
			if msg.String() == "ctrl+c" || msg.String() == "q" {
				return m, func() tea.Msg {
					return BackToMenuMsg{}
				}
			}
		}
	}

	return m, nil
}

func (m CalibreModel) handleResultsKeys(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "tab", "left", "right":
		// Toggle between filters (3 categories now)
		m.selectedFilter = (m.selectedFilter + 1) % 3
		m.viewportTop = 0
		return m, nil

	case "up", "k":
		if m.viewportTop > 0 {
			m.viewportTop--
		}
		return m, nil

	case "down", "j":
		if m.viewportTop < m.itemCount()-m.viewportSize {
			m.viewportTop++
		}
		return m, nil

	case "s":
		// Save report
		return m, m.saveReport()

	case "esc", "q":
		return m, func() tea.Msg {
			return BackToMenuMsg{}
		}
	}

	return m, nil
}

func (m CalibreModel) itemCount() int {
	if m.selectedFilter == 2 {
		return len(m.currentEmptyAuthors())
	}
	return len(m.currentItems())
}

func (m CalibreModel) currentItems() []CalibreBook {
	if m.scanResult == nil {
		return nil
	}
	switch m.selectedFilter {
	case 0:
		return m.scanResult.BooksWithoutFiles
	case 1:
		return m.scanResult.BooksWithoutMeta
	}
	// Filter 2 is empty authors - handled separately in renderResults
	return nil
}

// currentEmptyAuthors returns the list of empty author directories for display
func (m CalibreModel) currentEmptyAuthors() []string {
	if m.scanResult == nil {
		return nil
	}
	return m.scanResult.EmptyAuthors
}

// GetScanResult returns the scan result for inspection
func (m CalibreModel) GetScanResult() *CalibreScanResult {
	return m.scanResult
}

func (m CalibreModel) saveReport() tea.Cmd {
	return func() tea.Msg {
		if m.scanResult == nil {
			return nil
		}

		// Generate report filename
		timestamp := time.Now().Format("20060102-150405")
		filename := fmt.Sprintf("calibre-library-report-%s-*.md", timestamp)

		f := new(strings.Builder)

		// Write markdown report
		_, _ = fmt.Fprintf(f, "# Calibre Library Scan Report\n\n")
		_, _ = fmt.Fprintf(f, "**Library Path:** `%s`\n\n", report.Markdown(m.scanResult.LibraryPath))
		_, _ = fmt.Fprintf(f, "**Scan Date:** %s\n\n", time.Now().Format("2006-01-02 15:04:05"))
		_, _ = fmt.Fprintf(f, "**Scan Duration:** %s\n\n", m.scanResult.ScanDuration.Round(time.Millisecond))

		_, _ = fmt.Fprintf(f, "## Summary\n\n")
		_, _ = fmt.Fprintf(f, "| Metric | Count |\n")
		_, _ = fmt.Fprintf(f, "|--------|-------|\n")
		_, _ = fmt.Fprintf(f, "| Total Authors | %d |\n", m.scanResult.TotalAuthors)
		_, _ = fmt.Fprintf(f, "| Total Books | %d |\n", m.scanResult.TotalBooks)
		_, _ = fmt.Fprintf(f, "| Books without ebook files | %d |\n", len(m.scanResult.BooksWithoutFiles))
		_, _ = fmt.Fprintf(f, "| Books without metadata | %d |\n", len(m.scanResult.BooksWithoutMeta))
		_, _ = fmt.Fprintf(f, "| Empty author directories | %d |\n", len(m.scanResult.EmptyAuthors))
		_, _ = fmt.Fprintf(f, "\n")

		if len(m.scanResult.BooksWithoutFiles) > 0 {
			_, _ = fmt.Fprintf(f, "## Books Without Ebook Files (Metadata Only)\n\n")
			_, _ = fmt.Fprintf(f, "These folders contain metadata files but no actual ebook files.\n\n")
			_, _ = fmt.Fprintf(f, "| Author | Book Title | Path |\n")
			_, _ = fmt.Fprintf(f, "|--------|------------|------|\n")
			for _, book := range m.scanResult.BooksWithoutFiles {
				_, _ = fmt.Fprintf(f, "| %s | %s | `%s` |\n", report.Markdown(book.Author), report.Markdown(book.BookTitle), report.Markdown(book.BookPath))
			}
			_, _ = fmt.Fprintf(f, "\n")
		}

		if len(m.scanResult.BooksWithoutMeta) > 0 {
			_, _ = fmt.Fprintf(f, "## Books Without Metadata Files\n\n")
			_, _ = fmt.Fprintf(f, "These folders contain ebook files but are missing metadata (metadata.opf, cover).\n\n")
			_, _ = fmt.Fprintf(f, "| Author | Book Title | Ebook Files | Has Cover | Has OPF |\n")
			_, _ = fmt.Fprintf(f, "|--------|------------|-------------|-----------|----------|\n")
			for _, book := range m.scanResult.BooksWithoutMeta {
				files := strings.Join(book.EbookFiles, ", ")
				cover := "❌"
				if book.HasCover {
					cover = "✓"
				}
				opf := "❌"
				if book.HasOPF {
					opf = "✓"
				}
				_, _ = fmt.Fprintf(f, "| %s | %s | %s | %s | %s |\n", report.Markdown(book.Author), report.Markdown(book.BookTitle), report.Markdown(files), cover, opf)
			}
			_, _ = fmt.Fprintf(f, "\n")
		}

		if len(m.scanResult.EmptyAuthors) > 0 {
			_, _ = fmt.Fprintf(f, "## Empty Author Directories\n\n")
			_, _ = fmt.Fprintf(f, "These author folders contain no book subfolders.\n\n")
			for _, authorPath := range m.scanResult.EmptyAuthors {
				_, _ = fmt.Fprintf(f, "- `%s`\n", report.Markdown(authorPath))
			}
			_, _ = fmt.Fprintf(f, "\n")
		}

		for _, path := range m.scanResult.EmptyBooks {
			fmt.Fprintf(f, "- Empty book folder %s\n", report.Markdown(path))
		}
		for _, w := range m.scanResult.Warnings {
			fmt.Fprintln(f, report.Markdown(w))
		}
		path, err := report.Save(filename, f.String())
		return ReportSaveMsg{Path: path, Error: err}
	}
}

// View renders the model
func (m CalibreModel) View() string {
	switch m.state {
	case calibreStateScanning:
		return m.renderScanning()
	case calibreStateResults:
		return m.renderResults()

	}
	return ""
}

func (m CalibreModel) renderScanning() string {
	spinnerChar := string(styles.IconSpinner[m.spinner])

	title := styles.RenderTitle("📚 Calibre Library Scan")
	subtitle := styles.RenderSubtitle("Scanning library structure...")

	var progress string
	if m.scanTotal > 0 {
		progress = fmt.Sprintf("%s Scanning author %d of %d: %s",
			spinnerChar, m.scanProgress, m.scanTotal, report.Plain(m.currentAuthor))
	} else {
		progress = fmt.Sprintf("%s Discovering authors...", spinnerChar)
	}

	progressBox := styles.BorderStyle.
		Width(60).
		Render(progress)

	help := styles.MutedStyle.Render("Press Ctrl+C to cancel")

	content := lipgloss.JoinVertical(
		lipgloss.Left,
		title,
		subtitle,
		"",
		progressBox,
		"",
		help,
	)

	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, content)
}

func (m CalibreModel) renderResults() string {
	if m.scanResult == nil {
		return "No results"
	}

	title := styles.RenderTitle("📚 Calibre Library Scan")

	// Summary stats
	summary := fmt.Sprintf(
		"Library: %s\n"+
			"Authors: %d  |  Books: %d  |  Scan time: %s\n"+
			"\n"+
			"📁 Books without ebook files: %d\n"+
			"📋 Books without metadata: %d\n"+
			"🗂️  Empty author folders: %d",
		report.Plain(m.scanResult.LibraryPath),
		m.scanResult.TotalAuthors,
		m.scanResult.TotalBooks,
		m.scanResult.ScanDuration.Round(time.Millisecond),
		len(m.scanResult.BooksWithoutFiles),
		len(m.scanResult.BooksWithoutMeta),
		len(m.scanResult.EmptyAuthors),
	)

	if len(m.scanResult.EmptyBooks) > 0 {
		summary += fmt.Sprintf("\nEmpty book folders: %d", len(m.scanResult.EmptyBooks))
	}
	if len(m.scanResult.Warnings) > 0 {
		summary += fmt.Sprintf("\nReview %d skipped entries in saved report", len(m.scanResult.Warnings))
	}
	if m.saveStatus != "" {
		summary += "\n" + report.Plain(m.saveStatus)
	}
	summaryBox := styles.BorderStyle.Width(70).Render(summary)

	// Tab selector (3 tabs now)
	tab1 := "Without Files"
	tab2 := "Without Metadata"
	tab3 := "Empty Authors"
	switch m.selectedFilter {
	case 0:
		tab1 = styles.SelectedListItemStyle.Render("[" + tab1 + "]")
		tab2 = styles.MutedStyle.Render(" " + tab2 + " ")
		tab3 = styles.MutedStyle.Render(" " + tab3 + " ")
	case 1:
		tab1 = styles.MutedStyle.Render(" " + tab1 + " ")
		tab2 = styles.SelectedListItemStyle.Render("[" + tab2 + "]")
		tab3 = styles.MutedStyle.Render(" " + tab3 + " ")
	case 2:
		tab1 = styles.MutedStyle.Render(" " + tab1 + " ")
		tab2 = styles.MutedStyle.Render(" " + tab2 + " ")
		tab3 = styles.SelectedListItemStyle.Render("[" + tab3 + "]")
	}
	tabs := tab1 + "  " + tab2 + "  " + tab3

	// Items list - different handling for empty authors
	var itemsContent string
	if m.selectedFilter == 2 {
		// Empty authors view
		emptyAuthors := m.currentEmptyAuthors()
		if len(emptyAuthors) == 0 {
			itemsContent = styles.MutedStyle.Render("No empty author folders recorded.")
		} else {
			start := m.viewportTop
			end := start + m.viewportSize
			if end > len(emptyAuthors) {
				end = len(emptyAuthors)
			}

			for i := start; i < end; i++ {
				// Just show the author name (last component of path)
				authorName := report.Plain(filepath.Base(emptyAuthors[i]))
				itemsContent += authorName + "\n"
			}

			if len(emptyAuthors) > m.viewportSize {
				itemsContent += styles.MutedStyle.Render(fmt.Sprintf("\n... showing %d-%d of %d", start+1, end, len(emptyAuthors)))
			}
		}
	} else {
		// Books view
		items := m.currentItems()
		if len(items) == 0 {
			itemsContent = styles.MutedStyle.Render("No entries recorded in this category.")
		} else {
			start := m.viewportTop
			end := start + m.viewportSize
			if end > len(items) {
				end = len(items)
			}

			for i := start; i < end; i++ {
				book := items[i]
				line := fmt.Sprintf("%s / %s", report.Plain(book.Author), report.Plain(book.BookTitle))
				if m.selectedFilter == 1 && len(book.EbookFiles) > 0 {
					line += fmt.Sprintf(" [%s]", report.Plain(strings.Join(book.EbookFiles, ", ")))
				}
				itemsContent += line + "\n"
			}

			if len(items) > m.viewportSize {
				itemsContent += styles.MutedStyle.Render(fmt.Sprintf("\n... showing %d-%d of %d", start+1, end, len(items)))
			}
		}
	}

	listBox := styles.BorderStyle.Width(70).Height(m.viewportSize + 2).Render(itemsContent)

	// Help
	helpParts := []string{
		styles.RenderKeyBinding("tab", "switch category"),
		styles.RenderKeyBinding("↑/↓", "scroll"),
		styles.RenderKeyBinding("s", "save report"),
	}
	helpParts = append(helpParts, styles.RenderKeyBinding("q", "back"))
	help := strings.Join(helpParts, "  ")

	content := lipgloss.JoinVertical(
		lipgloss.Left,
		title,
		"",
		summaryBox,
		"",
		tabs,
		listBox,
		"",
		help,
	)

	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, content)
}

// ScanCalibreLibrary scans a Calibre library and returns the results

func ScanCalibreLibrary(path string, ch chan<- CalibreScanProgressMsg) *CalibreScanResult {
	return operations.ScanCalibre(context.Background(), path, func(current, total int, author string) {
		select {
		case ch <- CalibreScanProgressMsg{Current: current, Total: total, Author: author}:
		default:
		}
	})
}
