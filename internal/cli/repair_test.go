package cli

import (
	"bytes"
	"context"
	"github.com/petergi/ebook-mechanic-lib/pkg/ebmlib"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"

	"github.com/petergi/ebook-mechanic-cli/internal/operations"
)

func TestRepairInPlace_BackupOriginal(t *testing.T) {
	tmpDir := t.TempDir()
	src := filepath.Join(tmpDir, "book.epub")

	if err := os.WriteFile(src, []byte("test"), 0644); err != nil {
		t.Fatalf("failed to write src: %v", err)
	}

	op := operations.NewRepairOperation(context.Background())
	result, _, err := repairInPlace(op, src, operations.RepairSaveModeBackupOriginal, "")

	if err == nil && (result == nil || result.Success) {
		t.Fatal("unexpected publication")
	}
	if b, e := os.ReadFile(src); e != nil || string(b) != "test" {
		t.Fatal("changed input")
	}
}

func TestRunRepair_WithFile(t *testing.T) {
	tmpDir := t.TempDir()
	src := filepath.Join(tmpDir, "book.epub")

	if err := os.WriteFile(src, []byte("test"), 0644); err != nil {
		t.Fatalf("failed to write src: %v", err)
	}

	ctx := context.Background()
	flags := &repairFlags{
		noBackup:     true,
		skipValidate: true,
	}
	rootFlags := &RootFlags{Color: false, Format: "text"}

	_ = runRepair(ctx, src, flags, rootFlags)
}

func TestRepairInPlace_InvalidFile(t *testing.T) {
	op := operations.NewRepairOperation(context.Background())
	_, _, err := repairInPlace(op, "/non/existent", operations.RepairSaveModeBackupOriginal, "")
	if err == nil {
		t.Error("Expected error for non-existent file")
	}
}

func TestCLIVerifiedRepair(t *testing.T) {
	for _, batch := range []bool{false, true} {
		dir := t.TempDir()
		name := filepath.Join(dir, "book.pdf")
		data, err := os.ReadFile("../operations/testdata/no_eof.pdf")
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(name, data, 0600); err != nil {
			t.Fatal(err)
		}
		cmd := NewRootCmd()
		args := []string{"repair", name}
		if batch {
			args = []string{"batch", "repair", dir, "--progress", "none"}
		}
		cmd.SetArgs(args)
		err = cmd.Execute()
		if verifyFixture(t, name, data) != (err == nil) {
			t.Fatalf("repair status: %v", err)
		}
	}
}

func verifyFixture(t *testing.T, name string, orig []byte) bool {
	t.Helper()
	_, checked := reflect.TypeOf(ebmlib.RepairOptions{}).MethodByName("RepairTo")
	enabled := checked && runtime.GOOS == "darwin"
	data, err := os.ReadFile(name)
	if err != nil || bytes.Equal(data, orig) == enabled {
		t.Fatalf("enabled=%t: unexpected book, %v", enabled, err)
	}
	backups, err := filepath.Glob(filepath.Join(filepath.Dir(name), ".ebm", "backups", "*", "book.pdf"))
	if enabled {
		if err != nil || len(backups) != 1 {
			t.Fatal(backups, err)
		}
		b, e := os.ReadFile(backups[0])
		if e != nil || !bytes.Equal(b, orig) {
			t.Fatal("wrong backup")
		}
	}
	return enabled
}
