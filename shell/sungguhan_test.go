package shell_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/alphanusa/public_jentera_agent/windows/agent"
	"github.com/alphanusa/public_jentera_be/local"
)

// Temporary: the real programs on a real Windows.
func TestSungguhan(t *testing.T) {
	if os.Getenv("SUNGGUHAN") == "" {
		t.Skip()
	}
	control, err := agent.New(agent.Options{Dir: t.TempDir(), Secrets: noSecrets{}})
	must(t, err)
	logins := local.Logins(func(ctx context.Context, c local.Command) int { return control.Run(ctx, agent.Command(c)) })
	claude, codex := local.Place{Provider: "claude", Folder: "uji-claude"}, local.Place{Provider: "codex", Folder: "uji-codex"}
	look := func() {
		ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
		defer cancel()
		start := time.Now()
		found, err := logins.Look(ctx, []local.Place{{Provider: "claude"}, {Provider: "codex"}, claude, codex})
		t.Logf("look %v %+v %v", time.Since(start), found, err)
		if err != nil {
			t.Error(err)
		}
	}
	look()
	for _, at := range []local.Place{claude, codex} {
		ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
		start, codes := time.Now(), make(chan string, 1)
		linked := false
		err := logins.Login(ctx, at, codes, func(link string) {
			linked = true
			t.Logf("link %s %v %.60s", at.Provider, time.Since(start), link)
			if at.Provider == "claude" {
				codes <- "salah#salah\n"
			} else {
				cancel()
			}
		})
		cancel()
		t.Logf("login %s %v %v", at.Provider, time.Since(start), err)
		if !linked {
			t.Error("no link")
		}
	}
	look()
	for _, at := range []local.Place{claude, codex} {
		t.Logf("logout %s %v", at.Provider, logins.Logout(t.Context(), at))
	}
}
