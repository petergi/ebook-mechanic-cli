package operations

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRecoverCopy(t *testing.T) {
	root := t.TempDir()
	p, orig := fixture(t, root, "no_eof.pdf")
	result, _, err := NewRepairOperation(t.Context()).ExecuteWithSaveMode(p, RepairSaveModeBackupOriginal, t.TempDir())
	must(t, err)
	backup := result.BackupPath
	dir := filepath.Dir(backup)
	live, e := os.ReadFile(p)
	must(t, e)
	state, e := RecoverBook(t.Context(), p, backup, "")
	must(t, e)
	if state != "verified candidate present" {
		t.Fatal(state)
	}
	copyName := filepath.Join(root, "restored.PDF")
	_, e = RecoverBook(t.Context(), p, backup, copyName)
	must(t, e)
	assertBytes(t, copyName, orig)
	for _, out := range []string{copyName, p, backup, copyName + ".epub", filepath.Join(root, "absent", "new.pdf")} {
		if _, e = RecoverBook(t.Context(), p, backup, out); e == nil {
			t.Error("unsafe destination", out)
		}
	}
	alias := filepath.Join(root, "alias.pdf")
	must(t, os.Symlink(p, alias))
	if _, e = RecoverBook(t.Context(), p, backup, alias); e == nil {
		t.Fatal("followed symlink")
	}
	assertBytes(t, p, live)
	assertBytes(t, backup, orig)
	// Model an interruption before exchange by returning the throwaway book to its original bytes.
	must(t, os.WriteFile(p, orig, 0600))
	state, e = RecoverBook(t.Context(), p, backup, "")
	must(t, e)
	if state != "original present" {
		t.Fatal(state)
	}
	later := []byte("later user edit")
	must(t, os.WriteFile(p, later, 0600))
	dest := filepath.Join(root, "later.pdf")
	if _, e = RecoverBook(t.Context(), p, backup, dest); e == nil || !strings.Contains(e.Error(), "changed") {
		t.Fatal(e)
	}
	if _, e = os.Stat(dest); !errors.Is(e, os.ErrNotExist) {
		t.Fatal(e)
	}
	assertBytes(t, p, later)
	assertBytes(t, backup, orig)
	parent, e := os.Open(root)
	must(t, e)
	defer func() { _ = parent.Close() }()
	if verifyCopy(t.Context(), parent, copyName, "wrong") == nil || verifyCopy(t.Context(), parent, dest, "missing") == nil {
		t.Fatal("unverified output")
	}
	if _, e = RecoverBook(t.Context(), p, filepath.Join(dir, "intent.json"), ""); e == nil {
		t.Fatal("accepted journal as backup")
	}
}
func TestRecoveryRefusal(t *testing.T) {
	root := t.TempDir()
	p, orig := fixture(t, root, "missing_title.epub")
	r, e := NewRepairOperation(t.Context()).Execute(p)
	must(t, e)
	backup := r.BackupPath
	dir := filepath.Dir(backup)
	record := filepath.Join(dir, "intent.json")
	live, e := os.ReadFile(p)
	must(t, e)
	refuse := func(name, snap string) {
		t.Helper()
		if _, err := RecoverBook(t.Context(), name, snap, ""); err == nil {
			t.Fatal("unsafe recovery", name, snap)
		}
		assertBytes(t, p, live)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, e = RecoverBook(ctx, p, backup, ""); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
	refuse("bad.txt", backup)
	refuse(filepath.Join(root, "gone", "x.epub"), backup)
	refuse(p, backup+".missing")
	refuse(p, p)
	alias := filepath.Join(root, "alias")
	must(t, os.Symlink(backup, alias))
	refuse(p, alias)
	other, _ := fixture(t, t.TempDir(), "missing_title.epub")
	refuse(other, backup)
	must(t, os.Chmod(dir, 0755))
	refuse(p, backup)
	must(t, os.Chmod(dir, 0700))
	must(t, os.Chmod(record, 0644))
	refuse(p, backup)
	must(t, os.Chmod(record, 0600))
	must(t, os.WriteFile(backup, []byte("unexpected"), 0600))
	refuse(p, backup)
	must(t, os.WriteFile(backup, orig, 0600))
	hold := record + ".hold"
	must(t, os.Rename(record, hold))
	refuse(p, backup)
	must(t, os.WriteFile(record, []byte("bad json"), 0600))
	refuse(p, backup)
	data, e := os.ReadFile(hold)
	must(t, e)
	var i intent
	must(t, json.Unmarshal(data, &i))
	i.OriginalSHA256, i.CandidateSHA256 = i.CandidateSHA256, i.OriginalSHA256
	data, e = json.Marshal(i)
	must(t, e)
	must(t, os.WriteFile(record, data, 0600))
	must(t, os.WriteFile(backup, live, 0600))
	must(t, os.WriteFile(p, orig, 0600))
	if _, e = RecoverBook(t.Context(), p, backup, ""); e == nil || !strings.Contains(e.Error(), "revalidate") {
		t.Fatal(e)
	}
	assertBytes(t, p, orig)
}
