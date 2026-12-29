package operations

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unicode/utf8"

	"github.com/petergi/ebook-mechanic-lib/pkg/ebmlib"
	"golang.org/x/sys/unix"
)

// cloneACL is CLONE_ACL from Darwin's sys/clonefile.h.
const cloneACL = 0x0004

type intent struct {
	Original, Backup, Exchange      string
	OriginalSHA256, CandidateSHA256 string
}

func checkedLocation(path string) (string, error) {
	if !utf8.ValidString(path) {
		return "", errors.New("invalid path encoding")
	}
	rawDir, _ := filepath.Split(path)
	if rawDir != "" {
		if _, err := CheckedPath(rawDir); err != nil {
			return "", err
		}
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	// Reject ambiguous paths. macOS exposes /var and /tmp via /private.
	for _, alias := range []string{"/var", "/tmp"} {
		if abs == alias || strings.HasPrefix(abs, alias+"/") {
			abs = "/private" + abs
		}
	}
	dir := filepath.Dir(abs)
	real, err := filepath.EvalSymlinks(dir)
	if err != nil || real != dir {
		return "", fmt.Errorf("expected an accessible directory without symlinks: %q", dir)
	}
	for {
		switch strings.ToLower(filepath.Base(dir)) {
		case ".ebm", "invalid", "reports":
			return "", errors.New("repair is disabled in managed output folders")
		}
		if _, e := os.Lstat(filepath.Join(dir, "metadata.db")); !errors.Is(e, os.ErrNotExist) {
			return "", fmt.Errorf("cannot exclude managed Calibre library at %q", dir)
		}
		if dir == filepath.Dir(dir) {
			break
		}
		dir = filepath.Dir(dir)
	}
	return abs, nil
}

func privateDir(path string) error {
	if err := os.Mkdir(path, 0700); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode().Perm()&0077 != 0 || info.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) {
		return fmt.Errorf("unsafe backup directory %q", path)
	}
	return syncDirectory(filepath.Dir(path))
}

func syncDirectory(name string) error {
	d, err := os.Open(name)
	if err != nil {
		return err
	}
	return errors.Join(d.Sync(), d.Close())
}

func transactionDir(base, source string) (*os.File, error) {
	if base == "" {
		base = filepath.Dir(source)
	} else {
		var err error
		base, err = checkedLocation(base)
		if err != nil {
			return nil, err
		}
		if err = os.Mkdir(base, 0700); err != nil && !errors.Is(err, os.ErrExist) {
			return nil, err
		}
		if info, e := os.Lstat(base); e != nil || !info.IsDir() {
			return nil, fmt.Errorf("invalid backup base %q", base)
		}
		if _, e := checkedLocation(filepath.Join(base, "probe")); e != nil {
			return nil, e
		}
		if err = syncDirectory(filepath.Dir(base)); err != nil {
			return nil, err
		}
	}
	for _, part := range []string{".ebm", "backups"} {
		base = filepath.Join(base, part)
		if err := privateDir(base); err != nil {
			return nil, err
		}
	}
	name, err := os.MkdirTemp(base, "repair-")
	if err != nil {
		return nil, err
	}
	if err = syncDirectory(base); err != nil {
		return nil, err
	}
	return os.Open(name)
}

func digest(ctx context.Context, f *os.File) (string, error) {
	h := sha256.New()
	buf := make([]byte, 64<<10)
	for offset := int64(0); ; {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		n, err := f.ReadAt(buf, offset)
		offset += int64(n)
		if offset > MaxBookBytes {
			return "", errors.New("book exceeds size limit")
		}
		h.Write(buf[:n])
		if err == io.EOF {
			return fmt.Sprintf("%x", h.Sum(nil)), nil
		}
		if err != nil {
			return "", err
		}
	}
}

func sameEntry(name string, ref os.FileInfo) bool {
	info, err := os.Lstat(name)
	return err == nil && os.SameFile(info, ref) && info.Mode() == ref.Mode() && info.Size() == ref.Size() && info.ModTime().Equal(ref.ModTime()) && info.Sys().(*syscall.Stat_t).Nlink == 1
}

func openRegular(path string) (*os.File, os.FileInfo, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return nil, nil, err
	}
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() || !sameEntry(path, st) || st.Size() > MaxBookBytes {
		_ = f.Close()
		return nil, nil, fmt.Errorf("expected unchanged, unlinked regular book up to %d bytes: %q", MaxBookBytes, path)
	}
	return f, st, nil
}

// Bind system calls per transaction so partial failures can be exercised
// without changing other workers' operations.
type publication struct {
	*RepairOperation
	clone    func(int, int, string, int) error
	rename   func(int, string, int, string, uint32) error
	digest   func(context.Context, *os.File) (string, error)
	validate func(string) (*ebmlib.ValidationReport, error)
	preview  func(string) (*ebmlib.RepairPreview, error)
}

func (r *RepairOperation) publisher() publication {
	return publication{RepairOperation: r, clone: unix.Fclonefileat, rename: unix.RenameatxNp, digest: digest, validate: NewValidateOperation(r.ctx).Execute, preview: r.Preview}
}

func (r *RepairOperation) publish(name, ext, base string, w checkedWriter) (*ebmlib.RepairResult, error) {
	return r.publisher().run(name, ext, base, w)
}

func (r publication) run(name, ext, base string, w checkedWriter) (*ebmlib.RepairResult, error) {
	if _, err := CheckedPath(name); err != nil {
		return nil, err
	}
	path, err := checkedLocation(name)
	if err != nil {
		return nil, err
	}
	src, info, err := openRegular(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = src.Close() }()
	if r.expected != nil && !sameEntry(path, r.expected) {
		return nil, errors.New("source changed since planning")
	}
	if info.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) || info.Mode().Perm()&0600 != 0600 || info.Mode()&^os.ModePerm != 0 {
		return nil, errors.New("book must be owned, readable and writable by current user with ordinary permissions")
	}
	if err = unix.Flock(int(src.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		return nil, err
	}
	parent, err := os.Open(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	defer func() { _ = parent.Close() }()
	before, err := r.digest(r.ctx, src)
	if err != nil {
		return nil, err
	}
	// Avoid leaving backups for valid books. All work on invalid books uses the snapshot.

	initial, err := r.validate(path)
	if err != nil {
		return nil, err
	}
	if initial == nil {
		return nil, errors.New("missing validation result")
	}
	initial.FilePath = name
	if initial.IsValid {
		if after, e := r.digest(r.ctx, src); e != nil || after != before || !sameEntry(path, info) {
			return nil, errors.New("source changed during inspection")
		}
		return &ebmlib.RepairResult{Success: true, Report: initial}, nil
	}
	dir, err := transactionDir(base, path)
	if err != nil {
		return nil, fmt.Errorf("backup directory: %w", err)
	}
	defer func() { _ = dir.Close() }()
	i := intent{Original: path, OriginalSHA256: before, Backup: filepath.Join(dir.Name(), filepath.Base(path)), Exchange: filepath.Join(dir.Name(), ".exchange"+ext)}
	if filepath.Base(i.Backup) == filepath.Base(i.Exchange) {
		return nil, errors.New("reserved exchange name")
	}
	if err = r.clone(int(src.Fd()), int(dir.Fd()), filepath.Base(i.Backup), cloneACL); err != nil {
		return nil, fmt.Errorf("backup requires same-volume cloning: %w", err)
	}
	snap, ref, err := openRegular(i.Backup)
	if err != nil {
		return nil, err
	}
	defer func() { _ = snap.Close() }()
	sum, err := r.digest(r.ctx, snap)
	if err = errors.Join(err, snap.Sync(), dir.Sync()); err != nil {
		return nil, err
	}
	if sum != before {
		return nil, errors.New("snapshot differs from original")
	}
	report, err := r.validate(i.Backup)
	if err != nil {
		return nil, err
	}
	if report == nil || report.IsValid {
		return nil, errors.New("inconsistent snapshot validation")
	}
	report.FilePath = name
	result := &ebmlib.RepairResult{Report: report, BackupPath: i.Backup}
	preview, err := r.preview(i.Backup)
	if err != nil {
		return result, err
	}
	if preview == nil || !preview.CanAutoRepair || len(preview.Actions) == 0 {
		return result, ErrManual
	}
	preview.Actions = uniqueStubs(preview.Actions)
	candidate, err := stage(r.ctx, dir, snap, ref, ext, i.Exchange, preview, w)
	if err != nil {
		return result, err
	}
	checked, err := r.validate(i.Exchange)
	if err != nil {
		return result, err
	}
	if checked == nil || !checked.IsValid {
		return result, ErrInvalid
	}
	checked.FilePath = name
	cf, ci, err := openRegular(i.Exchange)
	if err != nil {
		return result, err
	}
	defer func() { _ = cf.Close() }()
	if ci.Mode() != info.Mode() || ci.Sys().(*syscall.Stat_t).Uid != info.Sys().(*syscall.Stat_t).Uid || ci.Sys().(*syscall.Stat_t).Gid != info.Sys().(*syscall.Stat_t).Gid {
		return result, errors.New("candidate ownership or permissions differ")
	}
	i.CandidateSHA256, err = r.digest(r.ctx, cf)
	if err != nil {
		return result, err
	}
	if i.CandidateSHA256 == before {
		return result, errors.New("candidate unchanged")
	}
	if err = writePhase(dir, "intent.json", i); err != nil {
		return result, err
	}
	// Reconfirm all three names and the pinned directories before the atomic exchange.
	for _, check := range []struct {
		file *os.File
		info os.FileInfo
		want string
	}{{cf, ci, i.CandidateSHA256}, {snap, ref, before}, {src, info, before}} {
		current, e := r.digest(r.ctx, check.file)
		if e != nil {
			return result, e
		}
		if current != check.want || !sameEntry(check.file.Name(), check.info) {
			return result, errors.New("book or recovery files changed before publication")
		}
	}
	for _, d := range []*os.File{dir, parent} {
		a, e := d.Stat()
		b, e2 := os.Lstat(d.Name())
		if e != nil || e2 != nil || !os.SameFile(a, b) {
			return result, errors.New("publication directory changed")
		}
	}
	if _, err = checkedLocation(path); err != nil {
		return result, err
	}
	if err = r.ctx.Err(); err != nil {
		return result, err
	}
	if err = r.rename(int(dir.Fd()), filepath.Base(i.Exchange), int(parent.Fd()), filepath.Base(path), unix.RENAME_SWAP); err != nil {
		return result, fmt.Errorf("exchange failed, backup %q: %w", i.Backup, err)
	}
	// Even after an interrupted exchange the exact displaced file remains available.
	candidate.BackupPath = i.Backup
	candidate.Report = checked
	err = errors.Join(parent.Sync(), dir.Sync())
	if !sameEntry(path, ci) || !sameEntry(i.Exchange, info) {
		err = errors.Join(err, errors.New("unexpected identity after publication"))
	}
	if err == nil {
		err = writePhase(dir, "committed.json", i)
	}
	if err != nil {
		candidate.Success = false
		return candidate, fmt.Errorf("%w in %q: %w", ErrRecovery, dir.Name(), err)
	}
	return candidate, nil
}

func stage(ctx context.Context, dir, snap *os.File, ref os.FileInfo, ext, name string, p *ebmlib.RepairPreview, w checkedWriter) (*ebmlib.RepairResult, error) {
	if err := unix.Fclonefileat(int(snap.Fd()), int(dir.Fd()), filepath.Base(name), cloneACL); err != nil {
		return nil, err
	}
	// Only truncate the new, private clone. Preserve native ACLs and xattrs.
	out, err := os.OpenFile(name, os.O_WRONLY|unix.O_NOFOLLOW, 0)
	if err != nil {
		return nil, err
	}
	st, err := out.Stat()
	if err != nil || !st.Mode().IsRegular() || os.SameFile(st, ref) || !sameEntry(name, st) {
		return nil, errors.Join(errors.New("unsafe candidate"), out.Close())
	}
	if err = out.Truncate(0); err != nil {
		return nil, errors.Join(err, out.Close())
	}
	result, err := w.RepairTo(ctx, ext, snap, ref.Size(), p, out)
	if result != nil {
		err = errors.Join(err, result.Error)
	}
	if err = errors.Join(err, out.Sync(), out.Close()); err != nil {
		return nil, err
	}
	if !complete(p, result) {
		return nil, errors.New("not all promised actions were applied")
	}
	return result, nil
}

func writePhase(dir *os.File, name string, i intent) error {
	f, err := os.OpenFile(filepath.Join(dir.Name(), name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	return errors.Join(json.NewEncoder(f).Encode(i), f.Sync(), f.Close(), dir.Sync())
}

func planSource(name string) (os.FileInfo, error) {
	if _, err := repairExtension(name); err != nil {
		return nil, err
	}
	if _, err := CheckedPath(name); err != nil {
		return nil, err
	}
	path, err := checkedLocation(name)
	if err != nil {
		return nil, err
	}
	f, st, err := openRegular(path)
	if err != nil {
		return nil, err
	}
	return st, f.Close()
}

func identity(info os.FileInfo) [2]uint64 {
	s := info.Sys().(*syscall.Stat_t)
	return [2]uint64{uint64(s.Dev), s.Ino}
}
