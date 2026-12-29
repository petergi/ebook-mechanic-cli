package models

import (
	tea "github.com/charmbracelet/bubbletea"
	"os"
	"path/filepath"
	"testing"
)

func TestNewCalibreModel(t *testing.T) {
	m := NewCalibreModel("/test/library", 80, 24)
	if m.libraryPath != "/test/library" {
		t.Errorf("expected libraryPath /test/library, got %s", m.libraryPath)
	}
	if m.width != 80 {
		t.Errorf("expected width 80, got %d", m.width)
	}
	if !m.scanning {
		t.Error("expected scanning to be true initially")
	}
}

func TestCalibreModel_GetScanResult(t *testing.T) {
	m := NewCalibreModel("/test", 80, 24)
	if m.GetScanResult() != nil {
		t.Error("expected nil scan result initially")
	}
}

func TestScanCalibreLibrary(t *testing.T) {
	// Create a temp Calibre-like library structure
	tmpDir := t.TempDir()

	// Create author directory
	authorDir := filepath.Join(tmpDir, "Test Author")
	if err := os.MkdirAll(authorDir, 0755); err != nil {
		t.Fatalf("failed to create author dir: %v", err)
	}

	// Create book with ebook file
	bookWithFile := filepath.Join(authorDir, "Good Book (123)")
	if err := os.MkdirAll(bookWithFile, 0755); err != nil {
		t.Fatalf("failed to create book dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(bookWithFile, "test.epub"), []byte("fake"), 0644); err != nil {
		t.Fatalf("failed to create epub: %v", err)
	}
	if err := os.WriteFile(filepath.Join(bookWithFile, "metadata.opf"), []byte("<opf/>"), 0644); err != nil {
		t.Fatalf("failed to create opf: %v", err)
	}

	// Create book with only metadata (no ebook)
	bookWithoutFile := filepath.Join(authorDir, "Orphan Book (456)")
	if err := os.MkdirAll(bookWithoutFile, 0755); err != nil {
		t.Fatalf("failed to create book dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(bookWithoutFile, "metadata.opf"), []byte("<opf/>"), 0644); err != nil {
		t.Fatalf("failed to create opf: %v", err)
	}
	if err := os.WriteFile(filepath.Join(bookWithoutFile, "cover.jpg"), []byte("fake"), 0644); err != nil {
		t.Fatalf("failed to create cover: %v", err)
	}

	// Create book with ebook but no metadata
	bookWithoutMeta := filepath.Join(authorDir, "No Meta Book (789)")
	if err := os.MkdirAll(bookWithoutMeta, 0755); err != nil {
		t.Fatalf("failed to create book dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(bookWithoutMeta, "book.pdf"), []byte("fake"), 0644); err != nil {
		t.Fatalf("failed to create pdf: %v", err)
	}

	// Scan the library
	result := ScanCalibreLibrary(tmpDir, nil)

	if result.TotalAuthors != 1 {
		t.Errorf("expected 1 author, got %d", result.TotalAuthors)
	}
	if result.TotalBooks != 3 {
		t.Errorf("expected 3 books, got %d", result.TotalBooks)
	}
	if len(result.BooksWithoutFiles) != 1 {
		t.Errorf("expected 1 book without files, got %d", len(result.BooksWithoutFiles))
	}
	if len(result.BooksWithoutMeta) != 1 {
		t.Errorf("expected 1 book without metadata, got %d", len(result.BooksWithoutMeta))
	}
}

func TestScanCalibreLibrary_EmptyAuthors(t *testing.T) {
	// Create a temp Calibre-like library structure
	tmpDir := t.TempDir()

	// Create an author with books
	authorWithBooks := filepath.Join(tmpDir, "Author With Books")
	if err := os.MkdirAll(authorWithBooks, 0755); err != nil {
		t.Fatalf("failed to create author dir: %v", err)
	}
	bookDir := filepath.Join(authorWithBooks, "Some Book (123)")
	if err := os.MkdirAll(bookDir, 0755); err != nil {
		t.Fatalf("failed to create book dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(bookDir, "test.epub"), []byte("fake"), 0644); err != nil {
		t.Fatalf("failed to create epub: %v", err)
	}

	// Create an empty author directory (no book subfolders)
	emptyAuthor := filepath.Join(tmpDir, "Empty Author")
	if err := os.MkdirAll(emptyAuthor, 0755); err != nil {
		t.Fatalf("failed to create empty author dir: %v", err)
	}

	// Create another empty author with just loose files (not book subfolders)
	emptyAuthorWithFiles := filepath.Join(tmpDir, "Empty Author With Files")
	if err := os.MkdirAll(emptyAuthorWithFiles, 0755); err != nil {
		t.Fatalf("failed to create empty author dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(emptyAuthorWithFiles, "random.txt"), []byte("junk"), 0644); err != nil {
		t.Fatalf("failed to create file: %v", err)
	}

	// Scan the library
	result := ScanCalibreLibrary(tmpDir, nil)

	if result.TotalAuthors != 3 {
		t.Errorf("expected 3 authors, got %d", result.TotalAuthors)
	}
	if result.TotalBooks != 1 {
		t.Errorf("expected 1 book, got %d", result.TotalBooks)
	}
	// Loose files disqualify an author directory.
	if len(result.EmptyAuthors) != 1 {
		t.Errorf("expected 1 empty author, got %d", len(result.EmptyAuthors))
	}
}

func TestCalibreReadOnly(t *testing.T) {
	dir := t.TempDir()
	book := filepath.Join(dir, "author", "title")
	if err := os.MkdirAll(book, 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"notes.docx", "cover.jpg", ".hidden", "title.mobi"} {
		if err := os.WriteFile(filepath.Join(book, name), []byte("keep"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	result := ScanCalibreLibrary(dir, nil)
	if len(result.BooksWithoutFiles) != 0 || len(result.Warnings) != 1 {
		t.Fatal(result)
	}
	m := NewCalibreModel(dir, 80, 24)
	model, _ := m.Update(CalibreScanCompleteMsg{Result: &CalibreScanResult{LibraryPath: "elsewhere"}})
	if model.(CalibreModel).scanResult != nil {
		t.Fatal("stale scan")
	}
	model, _ = m.Update(CalibreScanCompleteMsg{Result: result})
	for _, key := range "cy" {
		var cmd tea.Cmd
		model, cmd = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{key}})
		if cmd != nil {
			t.Fatal("unexpected cleanup command")
		}
	}
	if entries, err := os.ReadDir(book); err != nil || len(entries) != 4 {
		t.Fatal("changed folder")
	}
}
