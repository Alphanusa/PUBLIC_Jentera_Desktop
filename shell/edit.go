package shell

import (
	"errors"
	"net/url"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/alphanusa/public_jentera_desktop/editor"
	"github.com/alphanusa/public_jentera_desktop/gateway"
)

// editor returns the program for files of servers, without a path when there is none.
func (s *Shell) editor() editor.Editor {
	chosen, found := s.o.Store.Settings().Editor, editor.Find()
	if i := slices.IndexFunc(found, func(e editor.Editor) bool { return chosen == "" || e.Path == chosen }); i >= 0 {
		return found[i]
	}
	if chosen == "" {
		return editor.Editor{}
	}
	return editor.Named(chosen)
}

// editing lets a workspace open files of its servers in that program.
func (s *Shell) editing(id string) gateway.Editing {
	return gateway.Editing{
		Dir:    filepath.Join(s.o.EditDir, id),
		Editor: func() string { return s.editor().Name },
		Open:   func(file string) error { return editor.Open(s.editor().Path, file) },
		Stuck: func(e gateway.Edit) {
			place := "/file?" + url.Values{"server": {e.Server}, "path": {path.Dir(e.Path)}}.Encode()
			if skill, ok := strings.CutPrefix(e.Server, gateway.SkillPrefix); ok {
				place = "/skill/" + url.PathEscape(skill)
			}
			s.Tell(Notification{Title: brief(path.Base(e.Path)) + " belum tersimpan ke server", Body: e.Error, Workspace: id, Path: place})
		},
	}
}

// PickEditor asks for a program that was not found by itself.
func (s *Shell) PickEditor() error {
	program, err := s.o.Native.PickProgram("Pilih editor untuk file di server")
	if err != nil {
		s.o.Log.Error("choosing a program failed", "error", err)
		return errors.New("Pemilih program tidak bisa dibuka di komputer ini")
	}
	if program == "" {
		return nil
	}
	if err := editor.Check(program); err != nil {
		return err
	}
	settings := s.o.Store.Settings()
	settings.Editor = program
	if err := s.o.Store.SetSettings(settings); err != nil {
		return err
	}
	s.tell()
	return nil
}
