package report

import (
	"os"
	"runtime"
	"testing"
)

func TestPrivateExclusiveReports(t *testing.T) {
	t.Chdir(t.TempDir())
	a, err := Save("report-*.txt", "first")
	if err != nil {
		t.Fatal(err)
	}
	b, err := Save("report-*.txt", "second")
	if err != nil || a == b {
		t.Fatal("report overwritten", err)
	}
	if _, err := Create(a); err == nil {
		t.Fatal("accepted existing report")
	}
	info, err := os.Stat(a)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0 {
		t.Errorf("report is not private")
	}
	if runtime.GOOS == "windows" {
		return
	}
	if err := os.Symlink(a, "alias.json"); err != nil {
		t.Fatal(err)
	}
	if _, err := Create("alias.json"); err == nil {
		t.Fatal("followed a link")
	}
	if data, err := os.ReadFile(a); err != nil || string(data) != "first" {
		t.Error("lost report")
	}
}

func TestDisplayUntrustedText(t *testing.T) {
	if got := Plain("book\x1b]8;\n\u202e"); got != "book\\u001b]8;\\u000a\\u202e" {
		t.Fatal(got)
	}
	if got := Markdown("A&B|[x]"); got != "A&#38;B&#124;&#91;x&#93;" {
		t.Fatal(got)
	}
}

func TestReportDeliveryFailures(t *testing.T) {
	t.Chdir(t.TempDir())
	if _, err := Create("book.pdf"); err == nil {
		t.Fatal("ebook extension accepted")
	}
	f, err := Create("new.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = f.Close(); err != nil {
		t.Fatal(err)
	}
	if err = Write(f, "content"); err == nil {
		t.Fatal("closed descriptor accepted")
	}
	if err = os.WriteFile("reports", []byte("user data"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = Save("new-*.txt", "report"); err == nil {
		t.Fatal("accepted non-directory")
	}
	if data, err := os.ReadFile("reports"); err != nil || string(data) != "user data" {
		t.Fatal("overwrote user data")
	}
}

func TestSaveRejectsPathComponents(t *testing.T) {
	t.Chdir(t.TempDir())
	if _, err := Save("../not-here-*.txt", "x"); err == nil {
		t.Fatal("accepted path in file pattern")
	}
}

func TestMissingReportParent(t *testing.T) {
	t.Chdir(t.TempDir())
	if path, err := saveIn("missing/reports", "r-*.txt", "contents"); path != "" || !os.IsNotExist(err) {
		t.Fatal(path, err)
	}
}
