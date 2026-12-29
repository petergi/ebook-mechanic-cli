package cli

import (
	"bytes"
	"testing"
)

func TestNewRootCmd(t *testing.T) {
	cmd := NewRootCmd()
	if cmd.Use != "ebm" {
		t.Errorf("expected command name 'ebm', got %s", cmd.Use)
	}

	if !cmd.HasSubCommands() {
		t.Error("expected root command to have subcommands")
	}
}

func TestRootFlags_Defaults(t *testing.T) {
	cmd := NewRootCmd()

	format, _ := cmd.PersistentFlags().GetString("format")
	if format != "text" {
		t.Errorf("expected default format 'text', got %s", format)
	}

	color, _ := cmd.PersistentFlags().GetBool("color")
	if !color {
		t.Error("expected default color to be true")
	}
}

func TestVersion(t *testing.T) {
	root := NewRootCmd()
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetArgs([]string{"--version"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	if root.Version == "" || out.String() != "ebm version "+buildVersion()+"\n" {
		t.Fatal(out.String())
	}
}
