//go:build !headless

package main

import (
	"slices"
	"testing"

	"github.com/alphanusa/public_jentera_desktop/shell"
)

func TestTrayMenu(t *testing.T) {
	texts := func(state shell.State) []string {
		var list []string
		for _, e := range trayMenu(state) {
			switch e.kind {
			case trayForbid:
				list = append(list, "[x] "+e.label)
			case trayAllow:
				list = append(list, "[ ] "+e.label)
			case trayLine:
				list = append(list, "-")
			default:
				list = append(list, e.label)
			}
		}
		return list
	}
	lokal := shell.View{ID: "local", Name: "Lokal"}
	kantor := shell.View{ID: "k", Name: "Kantor", Host: "jentera.contoh.id"}
	pribadi := shell.View{ID: "p", Name: "Pribadi", Host: "pribadi.contoh.id"}

	state := shell.State{Workspaces: []shell.View{lokal, kantor, pribadi}, Computer: &shell.Computer{
		Links: []shell.ComputerLink{{Workspace: "k", Allowed: true}, {Workspace: "p"}},
		Sessions: []shell.ComputerSession{
			{Workspace: "k", Running: true}, {Workspace: "k", Running: true}, {Workspace: "k"},
		},
	}}
	want := []string{
		"2 sesi AI dari Kantor di komputer ini", "[x] Izinkan Kantor", "[ ] Izinkan Pribadi", "-",
		"Buka Jentera", "Hentikan semua sesi di komputer ini", "-", "Keluar dari aplikasi",
	}
	if got := texts(state); !slices.Equal(got, want) {
		t.Errorf("menu with terminals: %q", got)
	}
	want = []string{"Buka Jentera", "-", "Keluar dari aplikasi"}
	state.Computer = nil
	if got := texts(state); !slices.Equal(got, want) {
		t.Errorf("menu where this computer can not be controlled: %q", got)
	}
	state = shell.State{Workspaces: []shell.View{lokal}, Computer: &shell.Computer{}}
	if got := texts(state); !slices.Equal(got, want) {
		t.Errorf("menu without servers: %q", got)
	}
}
