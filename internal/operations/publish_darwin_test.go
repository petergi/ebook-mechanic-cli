package operations

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/petergi/ebook-mechanic-lib/pkg/ebmlib"
)

func fixture(t *testing.T, root, book string) (string, []byte) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", book))
	if err != nil {
		t.Fatal(err)
	}
	name := filepath.Join(root, "book"+filepath.Ext(book))
	if err = os.WriteFile(name, data, 0640); err != nil {
		t.Fatal(err)
	}
	return name, data
}
func assertBytes(t *testing.T, path string, want []byte) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(b, want) {
		t.Fatalf("unexpected data in %q (%v)", path, err)
	}
}
func TestPublication(t *testing.T) {
	_, enabled := any(ebmlib.RepairOptions{}).(checkedWriter)
	root := t.TempDir()
	base := filepath.Join(root, "recovery")
	var backups []string
	for _, file := range []string{"missing_title.epub", "no_eof.pdf", "no_container.epub", "no_header.pdf", "minimal.epub", "missing_title.epub"} {
		t.Run(file, func(t *testing.T) {
			name, orig := fixture(t, t.TempDir(), file)
			result, _, err := NewRepairOperation(t.Context()).ExecuteWithSaveMode(name, RepairSaveModeBackupOriginal, base)
			if !enabled || file == "no_container.epub" || file == "no_header.pdf" {
				if err == nil {
					t.Fatalf("unexpected success: %+v", result)
				}
				assertBytes(t, name, orig)
				return
			}
			if err != nil || !result.Success || result.Report == nil || !result.Report.IsValid {
				t.Fatal(err, result)
			}
			if file == "minimal.epub" {
				assertBytes(t, name, orig)
				if result.BackupPath != "" {
					t.Fatal("valid book backed up")
				}
				return
			}
			if len(result.ActionsApplied) == 0 {
				t.Fatal("no action")
			}
			for _, other := range backups {
				if result.BackupPath == other {
					t.Fatal("reused backup")
				}
			}
			backups = append(backups, result.BackupPath)
			assertBytes(t, result.BackupPath, orig)
			st, err := os.Stat(name)
			if err != nil || st.Mode().Perm() != 0640 {
				t.Fatalf("permissions %v %v", st, err)
			}
			for _, record := range []string{"intent.json", "committed.json"} {
				data, e := os.ReadFile(filepath.Join(filepath.Dir(result.BackupPath), record))
				var i intent
				if e != nil || json.Unmarshal(data, &i) != nil || i.OriginalSHA256 == i.CandidateSHA256 || i.Backup != result.BackupPath {
					t.Fatal("invalid record", e)
				}
				assertBytes(t, i.Exchange, orig)
			}
		})
	}
}

type intercept struct {
	checkedWriter
	after func()
}

func (w intercept) RepairTo(c context.Context, ext string, src io.ReaderAt, n int64, p *ebmlib.RepairPreview, dst io.Writer) (*ebmlib.RepairResult, error) {
	r, err := w.checkedWriter.RepairTo(c, ext, src, n, p, dst)
	w.after()
	return r, err
}

func TestPublicationStops(t *testing.T) {
	w, enabled := any(ebmlib.RepairOptions{}).(checkedWriter)
	if !enabled {
		return
	}
	for _, tc := range []string{"hardlink", "symlink", "cancel", "stale", "backup", "managed", "unwritable"} {
		t.Run(tc, func(t *testing.T) {
			root := t.TempDir()
			name, want := fixture(t, root, "no_eof.pdf")
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			path := name
			check := func(err error) {
				if err != nil {
					t.Fatal(err)
				}
			}
			hook := func() {}
			switch tc {
			case "cancel":
				hook = cancel
			case "stale":
				hook = func() { want = []byte("later edit"); check(os.WriteFile(name, want, 0600)) }
			case "hardlink":
				check(os.Link(name, name+".link"))
			case "symlink":
				path = name + ".pdf"
				check(os.Symlink(name, path))
			case "backup":
				check(os.WriteFile(filepath.Join(root, ".ebm"), []byte("sentinel"), 0600))
			case "managed":
				check(os.WriteFile(filepath.Join(root, "metadata.db"), nil, 0600))
			case "unwritable":
				check(os.Chmod(name, 0400))
			}
			_, err := NewRepairOperation(ctx).publish(path, ".pdf", "", intercept{w, hook})
			if err == nil || tc == "cancel" && !errors.Is(err, context.Canceled) {
				t.Fatal(tc, err)
			}
			assertBytes(t, name, want)
			if tc == "backup" {
				assertBytes(t, filepath.Join(root, ".ebm"), []byte("sentinel"))
			}
		})
	}
}

func TestAmbiguousPaths(t *testing.T) {
	root := t.TempDir()
	file, data := fixture(t, root, "no_eof.pdf")
	external := t.TempDir()
	if err := os.Mkdir(filepath.Join(external, "nested"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(external, "nested"), filepath.Join(root, "alias")); err != nil {
		t.Fatal(err)
	}
	other, want := fixture(t, external, "no_eof.pdf")
	for _, prefix := range []string{root + "/missing/..", root + "/alias/.."} {
		if _, err := NewRepairOperation(t.Context()).Execute(prefix + "/book.pdf"); err == nil {
			t.Error("ambiguous source accepted")
		}
		if _, err := FindFiles(prefix, FindFilesOptions{Recursive: true, MaxDepth: -1}); err == nil {
			t.Error("ambiguous root accepted")
		}
		if _, _, err := NewRepairOperation(t.Context()).ExecuteWithSaveMode(file, RepairSaveModeBackupOriginal, prefix+"/save"); err == nil {
			t.Error("ambiguous backup accepted")
		}
		assertBytes(t, file, data)
		assertBytes(t, other, want)
	}
}
