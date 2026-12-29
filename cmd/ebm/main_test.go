package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestProcessExit(t *testing.T) {
	if os.Getenv("EBM_TEST_CHILD") == "1" {
		os.Args = append([]string{"ebm"}, os.Args[3:]...)
		main()
		return
	}
	p := filepath.Join(t.TempDir(), "test.epub")
	if err := os.WriteFile(p, []byte("invalid"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		args []string
		code int
	}{
		{[]string{"--help"}, 0}, {[]string{"validate", p, "--format", "json"}, 1}, {[]string{"repair", p, "--no-backup"}, 1},
	} {
		cmd := exec.Command(os.Args[0], append([]string{"-test.run=^TestProcessExit$", "--"}, test.args...)...)
		cmd.Env = append(os.Environ(), "EBM_TEST_CHILD=1")
		data, err := cmd.Output()
		if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != test.code {
			t.Fatalf("%v failed, %v", test.args, err)
		}
		if test.args[0] == "validate" && !json.Valid(data) {
			t.Errorf("invalid JSON: %s", data)
		}
	}
}
