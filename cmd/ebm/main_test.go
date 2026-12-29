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

func TestDispatch(t *testing.T) {
	for _, mode := range []string{"tui", "cli"} {
		for _, failure := range []bool{false, true} {
			args := []string{"ebm"}
			if mode == "cli" {
				args = append(args, "validate")
			}
			var calls []string
			invoke := func(m string) error {
				calls = append(calls, m)
				if failure {
					return os.ErrInvalid
				}
				return nil
			}
			code := 0
			dispatch(args, func() error { return invoke("tui") }, func() error { return invoke("cli") }, func(c int) { code = c })
			if len(calls) != 1 || calls[0] != mode || code != 0 && code != 1 || (code == 1) != failure {
				t.Fatal(mode, calls, code)
			}
		}
	}
	old := os.Args
	defer func() { os.Args = old }()
	os.Args = []string{"ebm", "--help"}
	main()
}
