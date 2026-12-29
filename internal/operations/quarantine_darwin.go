package operations

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unicode/utf8"

	"golang.org/x/sys/unix"
)

// Review one explicitly unmanaged folder. Approval exists for this invocation only.
type FolderReview struct {
	From, To string
	Files    []string
	Phrase   string
}
type entrySnapshot struct {
	Name     string
	ID       [2]uint64
	Mode     os.FileMode
	Modified int64
	Digest   string
}
type moveRecord struct {
	Original, Stored string
	Parent           [2]uint64
	Entries          []entrySnapshot
}

func inspectFolder(ctx context.Context, path string, empty bool) ([]entrySnapshot, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	st, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !st.IsDir() || st.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) {
		return nil, errors.New("expected a directory owned by the current user")
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return nil, err
	}
	if empty != (len(entries) == 0) {
		return nil, errors.New("empty folders require separate --empty approval and must contain no entries")
	}
	snapshot := []entrySnapshot{{Name: filepath.Base(path), ID: identity(st), Mode: st.Mode(), Modified: st.ModTime().UnixNano()}}
	for _, e := range entries {
		if !Sidecar(e.Name()) || !e.Type().IsRegular() {
			return nil, fmt.Errorf("ineligible content %q", e.Name())
		}
		f, info, err := openRegular(filepath.Join(path, e.Name()))
		if err != nil {
			return nil, err
		}
		sum, err := digest(ctx, f)
		if err = errors.Join(err, f.Close()); err != nil {
			return nil, err
		}
		snapshot = append(snapshot, entrySnapshot{e.Name(), identity(info), info.Mode(), info.ModTime().UnixNano(), sum})
	}
	return snapshot, ctx.Err()
}

func recordMove(dir, name string, data []byte) error {
	f, err := os.OpenFile(filepath.Join(dir, name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	return errors.Join(err, f.Sync(), f.Close(), syncDirectory(dir))
}

type folderMover struct {
	mkdir   func(string, os.FileMode) error
	syncDir func(string) error
	record  func(string, string, []byte) error
	open    func(string) (*os.File, error)
	rename  func(int, string, int, string, uint32) error
}

func nativeMover() folderMover {
	return folderMover{mkdir: os.Mkdir, syncDir: syncDirectory, record: recordMove, open: os.Open, rename: unix.RenameatxNp}
}

// ReviewFolder never derives a destination from a record supplied on disk.
// A restore can only return to the same basename under the original parent.
func ReviewFolder(ctx context.Context, raw string, restore, empty bool, approve func(FolderReview) (bool, error)) error {
	return nativeMover().review(ctx, raw, restore, empty, approve)
}

func (m folderMover) review(ctx context.Context, raw string, restore, empty bool, approve func(FolderReview) (bool, error)) error {
	if _, err := CheckedPath(raw); err != nil {
		return err
	}
	path, err := filepath.Abs(raw)
	if err != nil {
		return err
	}
	if strings.HasPrefix(path, "/var/") || strings.HasPrefix(path, "/tmp/") {
		path = "/private" + path
	}
	if !utf8.ValidString(path) || strings.HasPrefix(filepath.Base(path), ".") || path == "/" {
		return errors.New("expected a named non-hidden book folder")
	}
	real, err := filepath.EvalSymlinks(path)
	if err != nil || real != path {
		return errors.New("links are not eligible")
	}
	original := path
	transaction := filepath.Join(filepath.Dir(path), ".ebm", "quarantine", rand.Text())
	stored := filepath.Join(transaction, filepath.Base(path))
	verb := "QUARANTINE"
	if restore {
		verb = "RESTORE"
		stored = path
		transaction = filepath.Dir(stored)
		q := filepath.Dir(transaction)
		managed := filepath.Dir(q)
		if filepath.Base(q) != "quarantine" || filepath.Base(managed) != ".ebm" {
			return errors.New("restore expects a recorded quarantine folder")
		}
		original = filepath.Join(filepath.Dir(managed), filepath.Base(path))
	}
	parent := filepath.Dir(original)
	root, err := os.Lstat(parent)
	if err != nil {
		return err
	}
	from, to := original, stored
	if restore {
		from, to = stored, original
	}
	check := func() ([]byte, error) {
		// Getwd can use a logical path through /var or another symlink.
		cwd, e := os.Getwd()
		if e != nil {
			return nil, e
		}
		cwd, e = filepath.EvalSymlinks(cwd)
		if e != nil {
			return nil, e
		}
		source, e := os.Lstat(from)
		if e != nil {
			return nil, e
		}
		for {
			ancestor, err := os.Stat(cwd)
			if err != nil {
				return nil, err
			}
			if os.SameFile(source, ancestor) {
				return nil, errors.New("cannot move the working directory")
			}
			if cwd == filepath.Dir(cwd) {
				break
			}
			cwd = filepath.Dir(cwd)
		}

		if _, e := checkedLocation(original); e != nil {
			return nil, e
		}
		if _, e := os.Lstat(to); !errors.Is(e, os.ErrNotExist) {
			return nil, errors.New("destination occupied or inaccessible")
		}
		current, e := os.Lstat(parent)
		if e != nil || !os.SameFile(current, root) {
			return nil, errors.New("collection parent changed")
		}
		canonical, e := filepath.EvalSymlinks(from)
		if e != nil || canonical != from {
			return nil, errors.New("source changed or linked")
		}
		entries, e := inspectFolder(ctx, from, empty)
		if e != nil {
			return nil, e
		}
		return json.Marshal(moveRecord{original, stored, identity(current), entries})
	}
	plan, err := check()
	if err != nil {
		return err
	}
	journal := filepath.Join(transaction, ".journal")
	if restore {
		st, e := os.Lstat(journal)
		if e != nil || !st.IsDir() || st.Mode().Perm()&0077 != 0 {
			return errors.New("unsafe quarantine journal")
		}
		info, e := os.Lstat(filepath.Join(journal, "intent.json"))
		if e != nil || !info.Mode().IsRegular() || info.Size() != int64(len(plan)) {
			return errors.New("missing or inconsistent quarantine record")
		}
		saved, e := os.ReadFile(filepath.Join(journal, "intent.json"))
		if e != nil || !bytes.Equal(plan, saved) {
			return errors.New("quarantine content or origin changed")
		}
	}
	var record moveRecord
	if err = json.Unmarshal(plan, &record); err != nil {
		return err
	}
	preview := FolderReview{From: from, To: to, Phrase: verb + " " + rand.Text()[:8]}
	for _, e := range record.Entries[1:] {
		preview.Files = append(preview.Files, filepath.Join(from, e.Name))
	}
	ok, err := approve(preview)
	if err != nil || !ok {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	if current, e := check(); e != nil || !bytes.Equal(current, plan) {
		return errors.New("folder changed since preview, request a new review")
	}
	phase := ""
	if !restore {
		for _, d := range []string{filepath.Join(parent, ".ebm"), filepath.Dir(transaction)} {
			if err = privateDir(d); err != nil {
				return err
			}
		}
		if err = m.mkdir(transaction, 0700); err != nil {
			return err
		}
		if err = m.mkdir(journal, 0700); err != nil {
			return err
		}
		if err = m.syncDir(transaction); err != nil {
			return err
		}
		if err = m.syncDir(filepath.Dir(transaction)); err != nil {
			return err
		}
	} else {
		phase = "restore-" + rand.Text() + "-"
	}
	if err = m.record(journal, phase+"intent.json", plan); err != nil {
		return err
	}
	src, err := m.open(filepath.Dir(from))
	if err != nil {
		return err
	}
	defer func() { _ = src.Close() }()
	dst, err := m.open(filepath.Dir(to))
	if err != nil {
		return err
	}
	defer func() { _ = dst.Close() }()
	for _, d := range []*os.File{src, dst} {
		st, e := d.Stat()
		actual, e2 := os.Lstat(d.Name())
		if e != nil || e2 != nil || !os.SameFile(st, actual) || !actual.IsDir() {
			return errors.New("move parent changed")
		}
	}
	if current, e := check(); e != nil || !bytes.Equal(current, plan) {
		return errors.New("folder changed, nothing moved")
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	if err = m.rename(int(src.Fd()), filepath.Base(from), int(dst.Fd()), filepath.Base(to), unix.RENAME_EXCL); err != nil {
		return err
	}
	err = errors.Join(src.Sync(), dst.Sync())
	st, e := os.Lstat(to)
	if e != nil || identity(st) != record.Entries[0].ID {
		err = errors.Join(err, errors.New("unexpected folder after move"))
	}
	if err == nil {
		err = m.record(journal, phase+"committed.json", plan)
	}
	if err != nil {
		return fmt.Errorf("move occurred, inspect %q and %q before retrying: %w", to, transaction, err)
	}
	return nil
}
