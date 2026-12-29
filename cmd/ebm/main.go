package main

import (
	"fmt"
	"os"

	"github.com/petergi/ebook-mechanic-cli/internal/cli"
	"github.com/petergi/ebook-mechanic-cli/internal/tui"
)

func main() {
	dispatch(os.Args, tui.Run, cli.Execute, os.Exit)
}

func dispatch(args []string, interactive, command func() error, exit func(int)) {
	if len(args) == 1 {
		if err := interactive(); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			exit(1)
		}
		return
	}
	if err := command(); err != nil {
		exit(1)
	}
}
