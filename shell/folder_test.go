package shell

import (
	"path/filepath"
	"testing"
)

func TestInOneDrive(t *testing.T) {
	home := t.TempDir()
	in := func(parts ...string) string { return filepath.Join(append([]string{home}, parts...)...) }
	t.Setenv("OneDrive", "")
	t.Setenv("OneDriveConsumer", "")
	t.Setenv("OneDriveCommercial", in("OneDrive - Kantor"))
	for path, want := range map[string]bool{
		in("OneDrive - Kantor"):                       true,
		in("OneDrive - Kantor", "Documents", "kerja"): true,
		in("OneDrive - Kantor lama"):                  false,
		in("projects"):                                false,
		home:                                          false,
	} {
		if got := inOneDrive(path); got != want {
			t.Errorf("inOneDrive(%q) = %v", path, got)
		}
	}
	t.Setenv("OneDriveCommercial", "")
	if inOneDrive(in("projects")) {
		t.Error("without OneDrive")
	}
}
