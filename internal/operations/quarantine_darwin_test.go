package operations

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestQuarantineRoundTrip(t *testing.T) {
	root := t.TempDir()
	for _, title := range []string{"first", "second", "empty", "restore-intent.json", "committed.json"} {
		name := filepath.Join(root, title)
		empty := title == "empty"
		must(t, os.Mkdir(name, 0700))
		var files []string
		if !empty {
			files = []string{"cover.jpg", "metadata.opf"}
		}
		for _, f := range files {
			must(t, os.WriteFile(filepath.Join(name, f), []byte(f+title), 0600))
		}
		original, err := os.Stat(name)
		must(t, err)
		var dst string
		must(t, ReviewFolder(t.Context(), name, false, empty, func(p FolderReview) (bool, error) {
			if len(p.Files) != len(files) || p.Phrase == "" {
				t.Fatal(p)
			}
			return false, nil
		}))
		if _, err = os.Lstat(filepath.Join(root, ".ebm")); title == "first" && !os.IsNotExist(err) {
			t.Fatal("preview wrote a file")
		}
		must(t, ReviewFolder(t.Context(), name, false, empty, func(p FolderReview) (bool, error) { dst = p.To; return true, nil }))
		if _, err = os.Lstat(name); !os.IsNotExist(err) {
			t.Fatal("source remained")
		}
		if _, err = os.Stat(filepath.Join(filepath.Dir(dst), ".journal", "committed.json")); err != nil {
			t.Fatal(err)
		}
		prior := filepath.Join(filepath.Dir(dst), ".journal", "restore-intent.json")
		must(t, os.WriteFile(prior, []byte("interrupted"), 0600))
		must(t, ReviewFolder(t.Context(), dst, true, empty, func(p FolderReview) (bool, error) { return true, nil }))
		assertBytes(t, prior, []byte("interrupted"))
		after, err := os.Stat(name)
		must(t, err)
		if !os.SameFile(original, after) {
			t.Fatal("different folder restored")
		}
		for _, f := range files {
			assertBytes(t, filepath.Join(name, f), []byte(f+title))
		}
	}
}

func TestQuarantineRejectsChanges(t *testing.T) {
	for _, test := range []string{"added", "modified", "hidden", "nested", "link", "cancel", "managed", "unknown", "occupied", "changed backup", "empty"} {
		t.Run(test, func(t *testing.T) {
			root := t.TempDir()
			name := filepath.Join(root, "title")
			must(t, os.Mkdir(name, 0700))
			file := filepath.Join(name, "cover.jpg")
			must(t, os.WriteFile(file, []byte("photo"), 0600))
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			switch test {
			case "managed":
				must(t, os.WriteFile(filepath.Join(root, "metadata.db"), nil, 0600))
			case "unknown":
				must(t, os.WriteFile(filepath.Join(name, "notes.docx"), nil, 0600))
			case "link":
				must(t, os.Symlink(file, filepath.Join(name, "metadata.opf")))
			case "hidden":
				must(t, os.WriteFile(filepath.Join(name, ".hidden"), nil, 0600))
			case "nested":
				must(t, os.Mkdir(filepath.Join(name, "nested"), 0700))
			}
			var dest string
			err := ReviewFolder(ctx, name, false, test == "empty", func(p FolderReview) (bool, error) {
				dest = p.To
				switch test {
				case "cancel":
					cancel()
				case "added":
					must(t, os.WriteFile(filepath.Join(name, "book.epub"), nil, 0600))
				case "modified":
					must(t, os.WriteFile(file, []byte("later"), 0600))
				}
				return true, nil
			})
			if test == "occupied" || test == "changed backup" {
				must(t, err)
				file = filepath.Join(dest, "cover.jpg")
				if test == "occupied" {
					must(t, os.Mkdir(name, 0700))
				} else {
					must(t, os.WriteFile(file, []byte("later"), 0600))
				}
				err = ReviewFolder(ctx, dest, true, false, func(p FolderReview) (bool, error) { return true, nil })
			}
			if err == nil {
				t.Fatal("accepted unsafe change")
			}
			if _, err = os.Stat(file); err != nil {
				t.Fatal(err)
			}
		})
	}
}
