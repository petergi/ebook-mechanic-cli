package operations

import (
	"context"
	"errors"
	"github.com/petergi/ebook-mechanic-lib/pkg/ebmlib"
	"golang.org/x/sys/unix"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type faultyWriter string

func (w faultyWriter) RepairTo(ctx context.Context, ext string, src io.ReaderAt, n int64, p *ebmlib.RepairPreview, dst io.Writer) (*ebmlib.RepairResult, error) {
	f := dst.(*os.File)
	dir := filepath.Dir(f.Name())
	if w == "partial" {
		return nil, io.ErrShortWrite
	}
	r, err := (ebmlib.RepairOptions{}).RepairTo(ctx, ext, src, n, p, dst)
	if err != nil {
		return nil, err
	}
	switch w {
	case "closed":
		err = f.Close()
	case "omitted":
		r.ActionsApplied = nil
	case "invalid":
		err = f.Truncate(0)
	case "mode":
		err = f.Chmod(0600)
	case "intent.json", "committed.json":
		err = os.WriteFile(filepath.Join(dir, string(w)), []byte("occupied"), 0600)
	case "managed":
		err = os.WriteFile(filepath.Join(filepath.Dir(filepath.Dir(filepath.Dir(dir))), "metadata.db"), nil, 0600)
	case "alias":
		err = os.Link(f.Name(), f.Name()+".link")
	case "detached":
		err = os.Rename(f.Name(), f.Name()+".moved")
	}
	return r, err
}
func TestPublicationFaults(t *testing.T) {
	for _, kind := range []faultyWriter{"partial", "closed", "omitted", "invalid", "mode", "intent.json", "committed.json", "managed", "alias", "detached"} {
		t.Run(string(kind), func(t *testing.T) {
			path, orig := fixture(t, t.TempDir(), "no_eof.pdf")
			must(t, os.Chmod(path, 0640))
			result, err := NewRepairOperation(t.Context()).publish(path, ".pdf", "", kind)
			if err == nil || result == nil || result.Success {
				t.Fatal(result, err)
			}
			assertBytes(t, result.BackupPath, orig)
			if kind == "committed.json" {
				if !errors.Is(err, ErrRecovery) {
					t.Fatal(err)
				}
				if v, e := NewValidateOperation(t.Context()).Execute(path); e != nil || !v.IsValid {
					t.Fatal(e)
				}
			} else {
				if errors.Is(err, ErrRecovery) {
					t.Fatal(err)
				}
				assertBytes(t, path, orig)
			}
			if kind == "intent.json" || kind == "committed.json" {
				assertBytes(t, filepath.Join(filepath.Dir(result.BackupPath), string(kind)), []byte("occupied"))
			}
		})
	}
}
func TestPreflightAndSourceIdentity(t *testing.T) {
	root := t.TempDir()
	path, orig := fixture(t, root, "no_eof.pdf")
	cfg := DefaultBatchConfig()
	cfg.SummaryOnly = true
	for _, bad := range []string{path, path + ".pdf", path + ".txt"} {
		rows := NewBatchProcessor(t.Context(), cfg).Execute([]string{path, bad}, OperationRepair)
		if len(rows) != 2 || rows[0].Error == nil || rows[1].Error == nil {
			t.Fatal(rows)
		}
		assertBytes(t, path, orig)
	}
	for _, folder := range []string{"reports", "INVALID", ".ebm"} {
		name, _ := fixture(t, makeFolder(t, root, folder), "no_eof.pdf")
		if _, e := planSource(name); e == nil {
			t.Fatal(name)
		}
	}
	if _, e := planSource(filepath.Join(root, "missing.pdf")); e == nil {
		t.Fatal("missing source")
	}
	link := filepath.Join(root, "link.pdf")
	must(t, os.Symlink(path, link))
	if _, e := planSource(link); e == nil {
		t.Fatal("linked source")
	}
	if _, e := checkedLocation("\xff"); e == nil {
		t.Fatal("invalid path")
	}
	parent := filepath.Join(root, "alias")
	must(t, os.Symlink(root, parent))
	if _, e := checkedLocation(filepath.Join(parent, "book.pdf")); e == nil {
		t.Fatal("linked ancestor")
	}
	if _, e := transactionDir(path, path); e == nil {
		t.Fatal("file as backup base")
	}
	if _, e := transactionDir(filepath.Join(root, "reports"), path); e == nil {
		t.Fatal("managed backup base")
	}
	if e := privateDir(filepath.Join(root, "missing", "sub")); e == nil {
		t.Fatal("missing parent")
	}
	if e := syncDirectory(filepath.Join(root, "missing")); e == nil {
		t.Fatal("synced missing folder")
	}
	ref, err := planSource(path)
	must(t, err)
	must(t, os.Chmod(path, 0660))
	op := NewRepairOperation(t.Context())
	op.expected = ref
	if _, e := op.Execute(path); e == nil || !strings.Contains(e.Error(), "changed since") {
		t.Fatal(e)
	}
	f, e := os.Open(path)
	must(t, e)
	must(t, unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB))
	if _, e = NewRepairOperation(t.Context()).Execute(path); e == nil {
		t.Fatal("ignored lock")
	}
	must(t, f.Close())
	if _, e = digest(t.Context(), f); e == nil {
		t.Fatal("read closed file")
	}
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	if _, e = NewRepairOperation(cancelled).publish(path, ".pdf", "", ebmlib.RepairOptions{}); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
	assertBytes(t, path, orig)
	other := filepath.Join(t.TempDir(), ".exchange.pdf")
	must(t, os.WriteFile(other, orig, 0600))
	if _, e = NewRepairOperation(t.Context()).Execute(other); e == nil || !strings.Contains(e.Error(), "reserved") {
		t.Fatal(e)
	}
	assertBytes(t, other, orig)
	name, original := fixture(t, t.TempDir(), "no_eof.pdf")
	row := NewBatchProcessor(t.Context(), cfg).Execute([]string{name}, OperationRepair)[0]
	if row.Status != "repaired" || row.Repair == nil || row.Repair.Report != nil || len(row.Repair.ActionsApplied) != 0 || !row.applied || row.outcome() != "repaired" {
		t.Fatal(row)
	}
	assertBytes(t, row.Repair.BackupPath, original)
}
func makeFolder(t *testing.T, base, component string) string {
	t.Helper()
	p := filepath.Join(base, component)
	must(t, os.Mkdir(p, 0700))
	return p
}
func TestReviewSafetyBoundaries(t *testing.T) {
	root := t.TempDir()
	folder := makeFolder(t, root, "title")
	approve := func(FolderReview) (bool, error) { return true, nil }
	link := filepath.Join(root, "link")
	must(t, os.Symlink(folder, link))
	for _, path := range []string{link, makeFolder(t, root, ".hidden"), filepath.Join(root, "absent")} {
		if e := ReviewFolder(t.Context(), path, false, true, approve); e == nil {
			t.Fatal(path)
		}
	}
	if e := ReviewFolder(t.Context(), folder, true, true, approve); e == nil {
		t.Fatal("missing journal")
	}
	t.Run("working directory", func(t *testing.T) {
		t.Chdir(folder)
		if e := ReviewFolder(t.Context(), folder, false, true, approve); e == nil {
			t.Fatal("moved current directory")
		}
	})
	c, cancel := context.WithCancel(t.Context())
	cancel()
	if _, e := inspectFolder(c, folder, true); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
	side := filepath.Join(folder, "cover.jpg")
	must(t, os.WriteFile(side, []byte("cover"), 0600))
	for _, bad := range []string{side, side + ".missing"} {
		if _, e := inspectFolder(t.Context(), bad, false); e == nil {
			t.Fatal(bad)
		}
	}
	must(t, os.Link(side, filepath.Join(root, "hardlink")))
	if _, e := inspectFolder(t.Context(), folder, false); e == nil {
		t.Fatal("hardlink")
	}
	if e := recordMove(root, "hardlink", nil); !errors.Is(e, os.ErrExist) {
		t.Fatal(e)
	}
	assertBytes(t, side, []byte("cover"))
	for _, scenario := range []string{"conflict", "bad journal", "bad record", "occupied root"} {
		t.Run(scenario, func(t *testing.T) {
			dir := t.TempDir()
			name := makeFolder(t, dir, "title")
			if scenario == "occupied root" {
				must(t, os.WriteFile(filepath.Join(dir, ".ebm"), nil, 0600))
			}
			var dest string
			err := ReviewFolder(t.Context(), name, false, true, func(p FolderReview) (bool, error) {
				dest = p.To
				if scenario == "conflict" {
					must(t, os.MkdirAll(filepath.Dir(dest), 0700))
				}
				return true, nil
			})
			if scenario == "conflict" || scenario == "occupied root" {
				if err == nil {
					t.Fatal("accepted unsafe directory")
				}
				if _, e := os.Stat(name); e != nil {
					t.Fatal(e)
				}
				return
			}
			must(t, err)
			journal := filepath.Join(filepath.Dir(dest), ".journal")
			if scenario == "bad journal" {
				must(t, os.Chmod(journal, 0755))
			} else {
				must(t, os.WriteFile(filepath.Join(journal, "intent.json"), nil, 0600))
			}
			if e := ReviewFolder(t.Context(), dest, true, true, approve); e == nil {
				t.Fatal("accepted bad journal")
			}
			if _, e := os.Stat(dest); e != nil {
				t.Fatal(e)
			}
		})
	}
}

func TestPublishCheckpoints(t *testing.T) {
	for _, at := range []string{"initial", "no initial", "valid changed", "clone", "lost clone", "backup read", "backup mismatch", "revalidate", "inconsistent", "preview", "candidate digest", "unchanged", "before exchange", "cancel", "exchange", "wrong identity"} {
		t.Run(at, func(t *testing.T) {
			book := "no_eof.pdf"
			if at == "valid changed" {
				book = "minimal.epub"
			}
			path, orig := fixture(t, t.TempDir(), book)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			pub := NewRepairOperation(ctx).publisher()
			fail := errors.New("injected " + at)
			validate := pub.validate
			pub.validate = func(p string) (*ebmlib.ValidationReport, error) {
				if filepath.Base(filepath.Dir(p)) == filepath.Base(filepath.Dir(path)) {
					switch at {
					case "initial":
						return nil, fail
					case "no initial":
						return nil, nil
					}
				} else if filepath.Base(p) == filepath.Base(path) {
					switch at {
					case "revalidate":
						return nil, fail
					case "inconsistent":
						return &ebmlib.ValidationReport{IsValid: true}, nil
					}
				}
				return validate(p)
			}
			var original string
			calls := 0
			pub.digest = func(c context.Context, f *os.File) (string, error) {
				calls++
				sum, e := digest(c, f)
				if e != nil {
					return "", e
				}
				switch calls {
				case 1:
					original = sum
				case 2:
					switch at {
					case "valid changed", "backup mismatch":
						return "changed", nil
					case "backup read":
						return "", fail
					}
				case 3:
					switch at {
					case "unchanged":
						return original, nil
					case "candidate digest":
						return "", fail
					}
				case 4:
					if at == "before exchange" {
						return "", fail
					}
				case 6:
					if at == "cancel" {
						cancel()
					}
				}
				return sum, nil
			}
			switch at {
			case "preview":
				pub.preview = func(string) (*ebmlib.RepairPreview, error) { return nil, fail }
			case "clone", "lost clone":
				pub.clone = func(int, int, string, int) error {
					if at == "clone" {
						return fail
					}
					return nil
				}
			case "exchange", "wrong identity":
				pub.rename = func(int, string, int, string, uint32) error {
					if at == "exchange" {
						return fail
					}
					return nil
				}
			}
			result, err := pub.run(path, filepath.Ext(path), "", ebmlib.RepairOptions{})
			if err == nil || result != nil && result.Success {
				t.Fatal("false success", err)
			}
			if (at == "wrong identity") != errors.Is(err, ErrRecovery) {
				t.Fatal(err)
			}
			switch at {
			case "initial", "clone", "backup read", "revalidate", "preview", "candidate digest", "before exchange", "exchange":
				if !errors.Is(err, fail) {
					t.Fatal(err)
				}
			case "cancel":
				if !errors.Is(err, context.Canceled) {
					t.Fatal(err)
				}
			case "lost clone":
				if !errors.Is(err, os.ErrNotExist) {
					t.Fatal(err)
				}
			}
			assertBytes(t, path, orig)
		})
	}
}
func TestQuarantineCheckpoints(t *testing.T) {
	for _, at := range []string{"mkdir", "sync transaction", "sync root", "intent", "open from", "open to", "parent", "changed", "rename", "identity", "committed"} {
		t.Run(at, func(t *testing.T) {
			dir := t.TempDir()
			folder := makeFolder(t, dir, "title")
			m := nativeMover()
			fail := errors.New("injected " + at)
			var stored string
			m.mkdir = func(name string, mode os.FileMode) error {
				if at == "mkdir" && filepath.Base(name) == ".journal" {
					return fail
				}
				return os.Mkdir(name, mode)
			}
			m.syncDir = func(path string) error {
				if at == "sync transaction" && filepath.Base(path) != "quarantine" || at == "sync root" && filepath.Base(path) == "quarantine" {
					return fail
				}
				return syncDirectory(path)
			}
			m.record = func(base, name string, b []byte) error {
				if name == at+".json" {
					return fail
				}
				if at == "changed" {
					must(t, os.WriteFile(filepath.Join(folder, "later"), nil, 0600))
				}
				return recordMove(base, name, b)
			}
			opens := 0
			m.open = func(p string) (*os.File, error) {
				opens++
				if opens == 1 && at == "open from" || opens == 2 && at == "open to" {
					return nil, fail
				}
				if at == "parent" && opens == 2 {
					f, e := os.Open(p)
					if e == nil {
						must(t, f.Close())
					}
					return f, e
				}
				return os.Open(p)
			}
			if at == "rename" || at == "identity" {
				m.rename = func(int, string, int, string, uint32) error {
					if at == "rename" {
						return fail
					}
					return nil
				}
			}
			e := m.review(t.Context(), folder, false, true, func(plan FolderReview) (bool, error) { stored = plan.To; return true, nil })
			if e == nil {
				t.Fatal("failed move reported success")
			}
			switch at {
			case "identity", "committed":
				if !strings.Contains(e.Error(), "move occurred") {
					t.Fatal(e)
				}
			case "parent", "changed":
				if !strings.Contains(e.Error(), "changed") {
					t.Fatal(e)
				}
			default:
				if !errors.Is(e, fail) {
					t.Fatal(e)
				}
			}
			if at == "committed" {
				folder = stored
			}
			if _, err := os.Stat(folder); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestStageNeverOverwrites(t *testing.T) {
	root := t.TempDir()
	path, orig := fixture(t, root, "no_eof.pdf")
	dir, e := os.Open(root)
	must(t, e)
	defer func() { _ = dir.Close() }()
	f, info, e := openRegular(path)
	must(t, e)
	defer func() { _ = f.Close() }()
	for _, name := range []string{path, filepath.Join(root, "missing", "target.pdf")} {
		if _, err := stage(t.Context(), dir, f, info, ".pdf", name, &ebmlib.RepairPreview{}, ebmlib.RepairOptions{}); err == nil {
			t.Fatal(name)
		}
		assertBytes(t, path, orig)
	}
}
