package operations

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// FindFilesOptions configures file discovery for batch operations
type FindFilesOptions struct {
	Repair     bool
	Warn       func(string)
	Recursive  bool
	MaxDepth   int      // -1 for unlimited
	Extensions []string // e.g., []string{".epub", ".pdf"}
	Ignore     []string // glob patterns
}

// CheckedPath refuses lexical normalization when it would select a different entry.
func CheckedPath(raw string) (string, error) {
	a, err := os.Lstat(raw)
	if err != nil {
		return "", err
	}
	clean := filepath.Clean(raw)
	b, err := os.Lstat(clean)
	if err != nil || !os.SameFile(a, b) {
		return "", fmt.Errorf("ambiguous path %q", raw)
	}
	return clean, nil
}

func FindFiles(root string, opts FindFilesOptions) ([]string, error) {
	return Discover(context.Background(), root, opts)
}

// Discover returns a complete selection or an error. No partial scan is dispatched.
func Discover(ctx context.Context, root string, opts FindFilesOptions) ([]string, error) {
	if opts.MaxDepth < -1 {
		return nil, fmt.Errorf("max-depth must be -1 or higher")
	}
	exts := map[string]bool{}
	for _, e := range opts.Extensions {
		e = "." + strings.ToLower(strings.TrimPrefix(e, "."))
		if e != ".epub" && e != ".pdf" {
			return nil, fmt.Errorf("unsupported extension %q", e)
		}
		exts[e] = true
	}
	for _, g := range opts.Ignore {
		if _, err := filepath.Match(g, ""); err != nil {
			return nil, fmt.Errorf("ignore pattern %q: %w", g, err)
		}
	}
	root, err := CheckedPath(root)
	if err != nil {
		return nil, err
	}
	var files []string
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err = ctx.Err(); err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		depth := 0
		if rel != "." {
			depth = 1 + strings.Count(rel, string(filepath.Separator))
		}
		name := strings.ToLower(d.Name())
		skip := opts.MaxDepth >= 0 && depth > opts.MaxDepth || name == ".ebm" || name == "invalid" || name == "reports" || rel != "." && strings.HasPrefix(name, ".")
		for _, g := range opts.Ignore {
			a, _ := filepath.Match(g, d.Name())
			b, _ := filepath.Match(g, rel)
			skip = skip || a || b
		}
		if d.IsDir() {
			if skip || (!opts.Recursive && depth > 0) {
				return filepath.SkipDir
			}
			return nil
		}
		if skip || !d.Type().IsRegular() {
			return nil
		}
		ext := filepath.Ext(name)
		if ext != ".epub" && ext != ".pdf" || len(exts) > 0 && !exts[ext] {
			return nil
		}
		if opts.Repair && rel != "." && strings.HasSuffix(strings.TrimSuffix(name, ext), "_original") {
			if opts.Warn != nil {
				opts.Warn(path)
			}
			return nil
		}
		info, e := d.Info()
		if e != nil {
			return e
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		files = append(files, path)
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	return files, ctx.Err()
}
