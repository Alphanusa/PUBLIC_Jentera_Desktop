// Package editor finds the text editors on this computer and opens files in them. It never
// asks the system which program belongs to a file: for a script that came from a server,
// that would run it.
package editor

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// Editor is a program that edits text in a window of its own.
type Editor struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

// known are editors by the places where they install themselves, the best first. A place
// without a folder is looked up in PATH.
var known = map[string][]Editor{
	"windows": {
		{"VS Code", `${LOCALAPPDATA}\Programs\Microsoft VS Code\Code.exe`},
		{"VS Code", `${ProgramFiles}\Microsoft VS Code\Code.exe`},
		{"Cursor", `${LOCALAPPDATA}\Programs\cursor\Cursor.exe`},
		{"VSCodium", `${LOCALAPPDATA}\Programs\VSCodium\VSCodium.exe`},
		{"VSCodium", `${ProgramFiles}\VSCodium\VSCodium.exe`},
		{"Zed", `${LOCALAPPDATA}\Programs\Zed\Zed.exe`},
		{"Sublime Text", `${ProgramFiles}\Sublime Text\sublime_text.exe`},
		{"Notepad++", `${ProgramFiles}\Notepad++\notepad++.exe`},
		{"Notepad++", `${ProgramFiles(x86)}\Notepad++\notepad++.exe`},
		{"Notepad", `${SystemRoot}\System32\notepad.exe`},
	},
	"linux": {
		{"VS Code", "code"},
		{"Cursor", "cursor"},
		{"VSCodium", "codium"},
		{"Zed", "zed"},
		{"Sublime Text", "subl"},
		{"Kate", "kate"},
		{"Text Editor", "gnome-text-editor"},
		{"gedit", "gedit"},
		{"Xed", "xed"},
		{"Mousepad", "mousepad"},
	},
	"darwin": {
		{"VS Code", "/Applications/Visual Studio Code.app"},
		{"Cursor", "/Applications/Cursor.app"},
		{"Zed", "/Applications/Zed.app"},
		{"Sublime Text", "/Applications/Sublime Text.app"},
		{"TextEdit", "/System/Applications/TextEdit.app"},
	},
}

// Find returns the known editors that are installed, the best first.
func Find() []Editor {
	found := []Editor{}
	for _, one := range known[runtime.GOOS] {
		path := os.Expand(one.Path, os.Getenv)
		if runtime.GOOS == "linux" {
			path, _ = exec.LookPath(path)
		}
		if filepath.IsAbs(path) && Check(path) == nil {
			found = append(found, Editor{one.Name, path})
		}
	}
	return found
}

// Named describes a program that the user chose.
func Named(program string) Editor {
	name := filepath.Base(program)
	return Editor{strings.TrimSuffix(name, filepath.Ext(name)), program}
}

// Check says why something can not be the editor.
func Check(program string) error {
	info, err := os.Stat(program)
	switch {
	case err != nil:
		return errors.New("Program itu tidak ada")
	case runtime.GOOS == "darwin" && bundle(program):
		return nil
	case !info.Mode().IsRegular(),
		// Windows gives a script to cmd.exe, which reads commands in the name of a file.
		runtime.GOOS == "windows" && !strings.EqualFold(filepath.Ext(program), ".exe"),
		runtime.GOOS != "windows" && info.Mode()&0o111 == 0:
		return errors.New("Itu bukan program yang bisa dijalankan")
	}
	return nil
}

func bundle(program string) bool { return strings.HasSuffix(program, ".app") }

// Open shows a file in an editor and does not wait until the user is done.
func Open(program, file string) error {
	if err := Check(program); err != nil {
		return err
	}
	c := exec.Command(program, file)
	if runtime.GOOS == "darwin" && bundle(program) {
		c = exec.Command("open", "-a", program, file)
	}
	// Windows does not delete a folder in which a program runs, and the file's own goes away.
	c.Dir, _ = os.UserHomeDir()
	if err := c.Start(); err != nil {
		return err
	}
	go func() { _ = c.Wait() }()
	return nil
}
