package cli

import (
	"os"
	"strings"
	"testing"
)

func TestRejectDangerousOptions(t *testing.T) {
	for _, args := range [][]string{
		{"batch", "validate", ".", "--remove-system-errors"},
		{"batch", "repair", ".", "--move-failed-repairs"},
		{"batch", "repair", ".", "--cleanup-empty-dirs"},
		{"repair", "book.epub", "--no-backup"},
		{"repair", "book.epub", "--skip-validate"},
		{"batch", "repair", ".", "--skip-validation"},
		{"validate", "book.epub", "-o", "book.epub"},
		{"validate", "book.epub", "-o", "report.json"},
		{"validate", "book.epub", "-o", "fixed.EPUB"},
		{"batch", "repair", ".", "--format", "oops"},
	} {
		t.Run(strings.Join(args, "_"), func(t *testing.T) {
			t.Chdir(t.TempDir())
			for _, p := range []string{"book.epub", "report.json"} {
				if err := os.WriteFile(p, []byte("sentinel"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			cmd := NewRootCmd()
			cmd.SetArgs(args)
			if err := cmd.Execute(); err == nil {
				t.Error("unsafe request accepted")
			}
			for _, p := range []string{"book.epub", "report.json"} {
				b, e := os.ReadFile(p)
				if e != nil || string(b) != "sentinel" {
					t.Errorf("changed %s", p)
				}
			}
			entries, _ := os.ReadDir(".")
			if len(entries) != 2 {
				t.Errorf("unexpected changes %v", entries)
			}
		})
	}
}
