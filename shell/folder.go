package shell

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

var errPicker = errors.New("Pemilih folder tidak bisa dibuka di komputer ini")

// PickProjectFolder asks where AI puts its work on this computer from now on. What is in
// the folder of before stays there.
func (s *Shell) PickProjectFolder() error {
	// The dialog of Windows does not open at a folder that is not there.
	start := s.o.Agent.ProjectFolder()
	for {
		if info, err := os.Stat(start); err == nil && info.IsDir() || filepath.Dir(start) == start {
			break
		}
		start = filepath.Dir(start)
	}
	folder, err := s.o.Native.PickFolder("Pilih folder project untuk AI", start)
	if err != nil {
		s.o.Log.Error("choosing a folder failed", "error", err)
		return errPicker
	}
	if folder == "" {
		return nil
	}
	return s.o.Agent.SetProjectFolder(folder)
}

// inOneDrive reports whether OneDrive copies the folder to the internet. Windows sets
// these for every account that is signed in there.
func inOneDrive(folder string) bool {
	for _, name := range []string{"OneDrive", "OneDriveConsumer", "OneDriveCommercial"} {
		if root := os.Getenv(name); root != "" {
			rest, err := filepath.Rel(root, folder)
			if err == nil && rest != ".." && !strings.HasPrefix(rest, ".."+string(filepath.Separator)) {
				return true
			}
		}
	}
	return false
}
