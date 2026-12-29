package cli

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Reply only to the fresh challenge emitted by this command.
type approvalWriter struct {
	output bytes.Buffer
	input  *os.File
	reply  string
	failAt string
}

func (w *approvalWriter) Write(p []byte) (int, error) {
	s := string(p)
	if w.failAt != "" && strings.Contains(s, w.failAt) {
		return 0, io.ErrShortWrite
	}
	if strings.HasPrefix(s, "Type ") {
		phrase, _, ok := strings.Cut(strings.TrimPrefix(s, "Type "), " to approve")
		if !ok {
			return 0, errors.New("unexpected prompt")
		}
		if w.reply == "yes" {
			w.reply = phrase
		}
		if w.reply != "" {
			if _, err := io.WriteString(w.input, w.reply+"\n"); err != nil {
				return 0, err
			}
		}
		if err := w.input.Close(); err != nil {
			return 0, err
		}
	}
	return w.output.Write(p)
}
func TestReviewCommand(t *testing.T) {
	parent := t.TempDir()
	folder := filepath.Join(parent, "Title")
	if err := os.Mkdir(folder, 0700); err != nil {
		t.Fatal(err)
	}
	invoke := func(path, reply, failAt string, args ...string) (string, error) {
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		old := os.Stdin
		os.Stdin = r
		defer func() { os.Stdin = old; _ = r.Close(); _ = w.Close() }()
		out := &approvalWriter{input: w, reply: reply, failAt: failAt}
		cmd := NewRootCmd()
		cmd.SetOut(out)
		cmd.SetArgs(append([]string{"quarantine", path}, args...))
		err = cmd.ExecuteContext(t.Context())
		return out.output.String(), err
	}
	if _, err := invoke(folder, "", ""); err == nil {
		t.Fatal("missing declaration")
	}
	if _, err := invoke(folder, "", "", "--unmanaged", "--format", "json"); err == nil {
		t.Fatal("unexpected format")
	}
	if s, e := invoke(folder, "", "", "--unmanaged", "--empty"); e != nil || !strings.Contains(s, "Preview only") {
		t.Fatal(s, e)
	}
	if _, e := invoke(folder, "", "Empty directory", "--unmanaged", "--empty"); !errors.Is(e, io.ErrShortWrite) {
		t.Fatal(e)
	}
	if e := os.WriteFile(filepath.Join(folder, "metadata.opf"), []byte("data"), 0600); e != nil {
		t.Fatal(e)
	}
	for _, test := range []struct{ reply, failAt string }{{"", "Move "}, {"", "metadata.opf"}, {"", "Type "}, {"", ""}, {"wrong", ""}} {
		if _, e := invoke(folder, test.reply, test.failAt, "--unmanaged", "--apply"); e == nil {
			t.Fatal("unexpected approval", test)
		}
		if _, e := os.Stat(folder); e != nil {
			t.Fatal(e)
		}
	}
	if s, e := invoke(folder, "yes", "", "--unmanaged", "--apply"); e != nil || !strings.Contains(s, "Moved to") {
		t.Fatal(s, e)
	}
	matches, e := filepath.Glob(filepath.Join(parent, ".ebm", "quarantine", "*", "Title"))
	if e != nil || len(matches) != 1 {
		t.Fatal(matches, e)
	}
	if _, err := invoke(matches[0], "yes", "Moved to", "--unmanaged", "--apply", "--restore"); !errors.Is(err, io.ErrShortWrite) || !strings.Contains(err.Error(), "move completed") {
		t.Fatal(err)
	}
	if b, e := os.ReadFile(filepath.Join(folder, "metadata.opf")); e != nil || string(b) != "data" {
		t.Fatal(e)
	}
}
