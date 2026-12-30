//go:build !windows

package main

import "os"

// fatal ends the app. The reason is in the log and on the terminal.
func fatal(error) { os.Exit(1) }
