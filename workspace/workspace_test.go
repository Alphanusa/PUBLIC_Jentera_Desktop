package workspace

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestParseAddress(t *testing.T) {
	for typed, want := range map[string]string{
		"jentera.contoh.id":              "https://jentera.contoh.id",
		" https://Jentera.Contoh.id/a?b": "https://jentera.contoh.id",
		"http://10.8.0.2:8080":           "http://10.8.0.2:8080",
		"http://localhost:5173/":         "http://localhost:5173",
		"http://100.100.1.1":             "http://100.100.1.1",
		"http://jentera.contoh.id":       "",
		"http://8.8.8.8":                 "",
		"ftp://jentera.contoh.id":        "",
		"https://user:pass@contoh.id":    "",
		"":                               "",
	} {
		got, err := ParseAddress(typed)
		if got != want || (err == nil) != (want != "") {
			t.Errorf("ParseAddress(%q) = %q, %v; want %q", typed, got, err, want)
		}
	}
}

func TestStoreKeepsItsList(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "jentera.json")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	office := Workspace{ID: "a", Name: "Kantor", Color: "blue", Address: "https://a.id", Port: 41000}
	if err := s.Put(office); err != nil {
		t.Fatal(err)
	}
	if err := s.Put(Workspace{ID: "b", Address: "https://a.id"}); !errors.Is(err, ErrExists) {
		t.Errorf("the same address twice: %v", err)
	}
	if err := s.Remove(LocalID); !errors.Is(err, ErrLocal) {
		t.Errorf("removing Local: %v", err)
	}
	if s, err = Open(path); err != nil {
		t.Fatal(err)
	}
	if list := s.List(); len(list) != 2 || list[0].ID != LocalID || list[1] != office || !s.Settings().Notifications {
		t.Errorf("after reopening: %+v", list)
	}
	// A file from before the setting existed.
	if err := os.WriteFile(path, []byte(`{"settings":{"notifications":false}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if old, err := Open(path); err != nil || old.Settings().Notifications || !old.Settings().AgentDone {
		t.Errorf("an older file: %+v, %v", old.Settings(), err)
	}
	if err := s.Remove("a"); err != nil || len(s.List()) != 1 {
		t.Errorf("removing: %v, %+v", err, s.List())
	}
}
