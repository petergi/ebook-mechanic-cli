package operations

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

// Never open a book named by the journal. Match it against caller-selected
// paths and derive the intent path from the explicit snapshot.
func readIntent(book, backup, ext string) (intent, error) {
	var plan intent
	dir := filepath.Dir(backup)
	root := filepath.Dir(dir)
	if filepath.Base(root) != "backups" || filepath.Base(filepath.Dir(root)) != ".ebm" || !strings.HasPrefix(filepath.Base(dir), "repair-") || filepath.Base(book) != filepath.Base(backup) {
		return plan, errors.New("expected the matching book in its private repair directory")
	}
	for _, p := range []string{dir, root, filepath.Dir(root)} {
		st, err := os.Lstat(p)
		if err != nil || !st.IsDir() || st.Mode().Perm()&0077 != 0 || st.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) {
			return plan, fmt.Errorf("unsafe recovery directory %q", p)
		}
	}
	f, st, err := openRegular(filepath.Join(dir, "intent.json"))
	if err != nil {
		return plan, err
	}
	defer func() { _ = f.Close() }()
	if st.Size() > 64<<10 || st.Mode().Perm()&0077 != 0 || st.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) {
		return plan, errors.New("unsafe repair intent")
	}
	data, err := io.ReadAll(io.LimitReader(f, 64<<10+1))
	if err != nil || int64(len(data)) != st.Size() {
		return plan, errors.New("cannot read stable repair intent")
	}
	if err = json.Unmarshal(data, &plan); err != nil {
		return plan, err
	}
	if plan.Original != book || plan.Backup != backup || plan.Exchange != filepath.Join(dir, ".exchange"+ext) || len(plan.CandidateSHA256) != 64 || plan.OriginalSHA256 == plan.CandidateSHA256 {
		return plan, errors.New("intent does not match this repair")
	}
	return plan, nil
}

func recoveryPath(raw string) (string, error) {
	clean, err := CheckedPath(raw)
	if err != nil {
		return "", err
	}
	abs, err := filepath.Abs(clean)
	if err != nil {
		return "", err
	}
	if strings.HasPrefix(abs, "/tmp/") || strings.HasPrefix(abs, "/var/") {
		abs = "/private" + abs
	}
	real, err := filepath.EvalSymlinks(abs)
	if err != nil || real != abs {
		return "", errors.New("recovery path must not contain links")
	}
	return abs, nil
}

// RecoverBook previews a single repair or copies the original to a fresh
// destination. Neither the live book nor the recovery files are replaced.
func RecoverBook(ctx context.Context, name, backup, output string) (string, error) {
	ext, err := repairExtension(name)
	if err != nil {
		return "", err
	}
	book, err := checkedLocation(name)
	if err != nil {
		return "", err
	}
	snapshot, err := recoveryPath(backup)
	if err != nil {
		return "", err
	}
	plan, err := readIntent(book, snapshot, ext)
	if err != nil {
		return "", err
	}
	src, ref, err := openRegular(snapshot)
	if err != nil {
		return "", err
	}
	defer func() { _ = src.Close() }()
	if sum, e := digest(ctx, src); e != nil || sum != plan.OriginalSHA256 {
		return "", errors.Join(errors.New("backup verification failed"), e)
	}
	live, info, err := openRegular(book)
	if err != nil {
		return "", err
	}
	defer func() { _ = live.Close() }()
	sum, err := digest(ctx, live)
	if err != nil {
		return "", err
	}
	var state string
	switch sum {
	case plan.OriginalSHA256:
		state = "original present"
	case plan.CandidateSHA256:
		v, e := NewValidateOperation(ctx).Execute(book)
		if e != nil || v == nil || !v.IsValid {
			return "", errors.Join(errors.New("recorded candidate did not revalidate"), e)
		}
		state = "verified candidate present"
	default:
		return "", errors.New("live book has changed, manual review required")
	}
	if !sameEntry(snapshot, ref) || !sameEntry(book, info) {
		return "", errors.New("recovery inputs changed")
	}
	if output == "" {
		return state, nil
	}
	dest, err := checkedLocation(output)
	if err != nil {
		return "", err
	}
	if strings.ToLower(filepath.Ext(dest)) != ext {
		return "", errors.New("choose a new file with the original extension")
	}
	parent, err := os.Open(filepath.Dir(dest))
	if err != nil {
		return "", err
	}
	defer func() { _ = parent.Close() }()
	if err = ctx.Err(); err != nil {
		return "", err
	}
	// Fclonefileat fails if the named destination already exists.
	if err = unix.Fclonefileat(int(src.Fd()), int(parent.Fd()), filepath.Base(dest), cloneACL); err != nil {
		return "", fmt.Errorf("clone to a fresh path on the same volume: %w", err)
	}
	if err = verifyCopy(ctx, parent, dest, plan.OriginalSHA256); err != nil {
		return "", fmt.Errorf("copy created at %q but verification failed: %w", dest, err)
	}
	return state, nil
}

func verifyCopy(ctx context.Context, parent *os.File, name, want string) error {
	f, info, err := openRegular(name)
	if err != nil {
		return err
	}
	got, e := digest(ctx, f)
	if got != want || !sameEntry(name, info) {
		e = errors.Join(e, errors.New("copy differs from original"))
	}
	return errors.Join(e, f.Sync(), f.Close(), parent.Sync())
}
