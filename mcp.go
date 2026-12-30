package main

import (
	"os"
	"slices"

	"github.com/alphanusa/public_jentera_desktop/stdio"
)

// relay does what AI apps on this computer start the program for (see package stdio). It
// reports false when this is the app itself.
func relay() bool {
	if !slices.Equal(os.Args[1:], []string{stdio.Command}) {
		return false
	}
	dir, err := dataDir()
	if err == nil {
		err = stdio.Connect(dir, os.Stdin, os.Stdout)
	}
	if err != nil {
		_, _ = os.Stderr.WriteString(err.Error() + "\n")
		os.Exit(1)
	}
	return true
}
