package main

import "golang.org/x/sys/windows"

// fatal shows why the app can not start. A program with a window has no console on Windows.
func fatal(err error) {
	text, _ := windows.UTF16PtrFromString("Jentera tidak bisa dibuka.\n\n" + err.Error())
	title, _ := windows.UTF16PtrFromString("Jentera")
	_, _ = windows.MessageBox(0, text, title, windows.MB_ICONERROR|windows.MB_SETFOREGROUND)
	windows.Exit(1)
}
