package shell

import (
	"strings"
	"testing"

	"github.com/alphanusa/public_jentera_desktop/gateway"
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

func long(n int) string { return strings.Repeat("é", n) + "…" }
