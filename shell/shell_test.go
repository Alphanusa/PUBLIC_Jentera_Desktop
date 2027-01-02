package shell

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/alphanusa/public_jentera_desktop/gateway"
	"github.com/alphanusa/public_jentera_desktop/workspace"
)

func TestWish(t *testing.T) {
	folder := "/srv/toko"
	for want, a := range map[string]gateway.Access{
		"ChatGPT meminta akses server web-1":       {Kind: "server", Server: &gateway.Named{Name: "web-1"}},
		"ChatGPT meminta akses folder /srv/toko":   {Kind: "folder", Folder: &folder},
		"ChatGPT meminta akses sesi a b":           {Kind: "session", Session: &gateway.Named{Name: "a\n\u202eb"}, Server: &gateway.Named{Name: "web-1"}},
		"ChatGPT meminta akses daftar tugas Rilis": {Kind: "task_list", TaskList: &gateway.Named{Name: "Rilis"}},
		"ChatGPT meminta kendali sesi build":       {Kind: "handover", Session: &gateway.Named{Name: "build"}},
		"ChatGPT meminta akses server " + long(79): {Kind: "server", Server: &gateway.Named{Name: strings.Repeat("é", 200)}},
		"ChatGPT meminta akses":                    {Kind: "baru"},
	} {
		a.Connection.Name = "ChatGPT"
		if got := wish(a); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
}

// desk is a desktop that only shows notifications.
type desk struct {
	Native
	shown   []string
	focused bool
}

func (d *desk) Focused() bool         { return d.focused }
func (d *desk) Notify(n Notification) { d.shown = append(d.shown, n.Title) }

func TestTellFollowsTheSettings(t *testing.T) {
	store, err := workspace.Open(filepath.Join(t.TempDir(), "workspace.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Put(workspace.Workspace{ID: "a", Name: "Kantor", Address: "https://a.id"}); err != nil {
		t.Fatal(err)
	}
	d := &desk{}
	s := &Shell{o: Options{Store: store, Native: d}, active: "a"}
	for _, test := range []struct {
		needs, done, focused bool
		want                 string
	}{
		{true, true, false, "selesai di Kantor, gagal di Kantor, bertanya di Kantor, Izin"},
		{false, true, false, "selesai di Kantor, gagal di Kantor"},
		{true, false, false, "bertanya di Kantor, Izin"},
		{true, true, true, ""},
	} {
		if err := store.SetSettings(workspace.Settings{Notifications: test.needs, AgentDone: test.done}); err != nil {
			t.Fatal(err)
		}
		d.shown, d.focused = nil, test.focused
		for _, one := range [][2]string{{"agent_done", "selesai"}, {"agent_failed", "gagal"}, {"agent_waiting", "bertanya"}} {
			s.noticed("a", gateway.Notice{Kind: one[0], Title: one[1]})
		}
		s.Tell(Notification{Title: "Izin", Workspace: "a"})
		if got := strings.Join(d.shown, ", "); got != test.want {
			t.Errorf("%+v: %q", test, got)
		}
	}
}

func long(n int) string { return strings.Repeat("é", n) + "…" }
