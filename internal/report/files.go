// Package report handles report delivery independently of book operations.
package report

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Create reserves a new report. Never follow an existing destination or truncate a file.
func Create(path string) (*os.File, error) {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".txt", ".md", ".json", ".markdown":
	default:
		return nil, fmt.Errorf("choose a new .txt, .md or .json path for the report")
	}
	return os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
}

func Write(f *os.File, content string) error {
	_, err := f.WriteString(content)
	return errors.Join(err, f.Sync(), f.Close())
}

func Save(pattern, content string) (string, error) {
	return saveIn("reports", pattern, content)
}
func saveIn(dir, pattern, content string) (string, error) {
	if err := os.Mkdir(dir, 0700); err != nil && !errors.Is(err, os.ErrExist) {
		return "", err
	}
	st, err := os.Lstat(dir)
	if err != nil || !st.IsDir() {
		return "", errors.Join(errors.New("reports must be an accessible directory without links"), err)
	}
	f, err := os.CreateTemp(dir, pattern)
	if err != nil {
		return "", err
	}
	if err := Write(f, content); err != nil {
		return "", err
	}
	return filepath.Abs(f.Name())
}
