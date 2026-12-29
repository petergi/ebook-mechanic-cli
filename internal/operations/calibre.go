package operations

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func Sidecar(name string) bool {
	switch strings.ToLower(name) {
	case "metadata.opf", "cover.jpg", "cover.jpeg", "cover.png":
		return true
	}
	return false
}

// CalibreBook represents a book folder in a Calibre library
type CalibreBook struct {
	AuthorPath string   // Full path to author directory
	Author     string   // Author name
	BookPath   string   // Full path to book directory
	BookTitle  string   // Book title (folder name)
	EbookFiles []string // List of ebook files found
	HasCover   bool     // Has cover.jpg/jpeg/png
	HasOPF     bool     // Has metadata.opf
}

// CalibreAuthor represents an author in a Calibre library
type CalibreAuthor struct {
	Path  string        // Full path to author directory
	Name  string        // Author name
	Books []CalibreBook // Books by this author
}

// CalibreScanResult holds the results of a Calibre library scan
type CalibreScanResult struct {
	LibraryPath       string          // Root path of the library
	Authors           []CalibreAuthor // All authors found
	BooksWithoutFiles []CalibreBook   // Books with no ebook files (metadata only)
	BooksWithoutMeta  []CalibreBook   // Books with ebook files but no metadata
	EmptyAuthors      []string        // Author directories with no book subdirectories
	Warnings          []string
	EmptyBooks        []string
	TotalAuthors      int
	TotalBooks        int
	ScanDuration      time.Duration
}

func ScanCalibre(ctx context.Context, libraryPath string, progress func(int, int, string)) *CalibreScanResult {
	startTime := time.Now()
	result := &CalibreScanResult{
		LibraryPath: libraryPath,
	}

	// Supported ebook extensions
	ebookExts := map[string]bool{
		".epub": true, ".pdf": true, ".mobi": true, ".azw": true, ".azw3": true,
		".azw4": true, ".kfx": true, ".cbz": true, ".cbr": true, ".fb2": true,
		".lit": true, ".pdb": true, ".txt": true, ".rtf": true, ".djvu": true,
	}

	// First, discover all author directories
	clean, err := CheckedPath(libraryPath)
	if err != nil {
		result.Warnings = append(result.Warnings, err.Error())
		return result
	}
	info, err := os.Lstat(clean)
	if err != nil || !info.IsDir() {
		result.Warnings = append(result.Warnings, "Expected a directory")
		return result
	}
	authorDirs, err := os.ReadDir(clean)
	if err != nil {
		result.Warnings = append(result.Warnings, err.Error())
		return result
	}

	var authors []string
	for _, entry := range authorDirs {
		if entry.IsDir() && !strings.HasPrefix(entry.Name(), ".") {
			authors = append(authors, entry.Name())
		}
	}

	result.TotalAuthors = len(authors)

	// Scan each author
	for i, authorName := range authors {
		authorPath := filepath.Join(libraryPath, authorName)

		if ctx.Err() != nil {
			result.Warnings = append(result.Warnings, ctx.Err().Error())
			return result
		}
		if progress != nil {
			progress(i+1, len(authors), authorName)
		}
		author := CalibreAuthor{
			Path: authorPath,
			Name: authorName,
		}

		// Scan book directories within author
		bookDirs, err := os.ReadDir(authorPath)
		if err != nil {
			result.Warnings = append(result.Warnings, err.Error())
			continue
		}

		// Filter to only book subdirectories
		var bookSubdirs []os.DirEntry
		for _, entry := range bookDirs {
			if entry.IsDir() && !strings.HasPrefix(entry.Name(), ".") {
				bookSubdirs = append(bookSubdirs, entry)
			}
		}

		// Check if author directory is empty (no book subdirectories)
		if len(bookDirs) == 0 {
			result.EmptyAuthors = append(result.EmptyAuthors, authorPath)
			result.Authors = append(result.Authors, author)
			continue
		}

		for _, bookEntry := range bookSubdirs {
			if ctx.Err() != nil {
				result.Warnings = append(result.Warnings, ctx.Err().Error())
				return result
			}

			bookPath := filepath.Join(authorPath, bookEntry.Name())
			book := CalibreBook{
				AuthorPath: authorPath,
				Author:     authorName,
				BookPath:   bookPath,
				BookTitle:  bookEntry.Name(),
			}

			// Scan book contents
			bookContents, err := os.ReadDir(bookPath)
			if err != nil {
				result.Warnings = append(result.Warnings, err.Error())
				continue
			}

			unknown := false
			for _, item := range bookContents {
				if !item.Type().IsRegular() {
					unknown = true
					continue
				}

				name := strings.ToLower(item.Name())
				ext := strings.ToLower(filepath.Ext(item.Name()))

				// Check for ebook files
				if ebookExts[ext] {
					book.EbookFiles = append(book.EbookFiles, item.Name())
				}

				// Check for cover
				if name == "cover.jpg" || name == "cover.jpeg" || name == "cover.png" {
					book.HasCover = true
				}

				// Check for metadata
				if !ebookExts[ext] && !Sidecar(name) {
					unknown = true
				}
				if name == "metadata.opf" {
					book.HasOPF = true
				}
			}

			author.Books = append(author.Books, book)
			result.TotalBooks++

			// Categorize
			if unknown {
				result.Warnings = append(result.Warnings, "Unrecognized content in "+bookPath)
			} else if len(bookContents) == 0 {
				result.EmptyBooks = append(result.EmptyBooks, bookPath)
			} else if len(book.EbookFiles) == 0 {
				result.BooksWithoutFiles = append(result.BooksWithoutFiles, book)
			} else if !book.HasOPF && !book.HasCover {
				result.BooksWithoutMeta = append(result.BooksWithoutMeta, book)
			}
		}

		result.Authors = append(result.Authors, author)
	}

	result.ScanDuration = time.Since(startTime)
	return result
}
