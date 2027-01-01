package editor

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestFindAndOpen(t *testing.T) {
	if runtime.GOOS != "linux" {
		// Notepad belongs to Windows itself.
		if found := Find(); len(found) == 0 {
			t.Error("no editor found")
		}
		return
	}
	dir := t.TempDir()
	t.Setenv("PATH", dir+":/usr/bin:/bin")
	script := "#!/bin/sh\nprintf %s \"$1\" > " + dir + "/opened\n"
	if err := os.WriteFile(filepath.Join(dir, "code"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	found := Find()
	if len(found) == 0 || found[0] != (Editor{"VS Code", filepath.Join(dir, "code")}) {
		t.Fatal(found)
	}
	file := dir + `/spasi "dan" $(touch x).txt`
	if err := Open(found[0].Path, file); err != nil {
		t.Fatal(err)
	}
	for range 100 {
		if got, _ := os.ReadFile(dir + "/opened"); string(got) == file {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Error("the editor did not get the file")
}

func TestCheck(t *testing.T) {
	dir := t.TempDir()
	text := filepath.Join(dir, "catatan.txt")
	if err := os.WriteFile(text, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, no := range []string{"", dir, text, filepath.Join(dir, "hilang.exe")} {
		if Check(no) == nil {
			t.Errorf("%q can not be an editor", no)
		}
	}
	program, _ := os.Executable()
	if err := Check(program); err != nil {
		t.Error(err)
	}
}
