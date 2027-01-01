package shell_test

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/alphanusa/public_jentera_agent/windows/agent"
	"github.com/alphanusa/public_jentera_be/local"
)

// TestMain lets a copy of this program be Claude Code.
func TestMain(m *testing.M) {
	if strings.TrimSuffix(filepath.Base(os.Args[0]), ".exe") == "claude" {
		os.Exit(claude(strings.Join(os.Args[1:], " ")))
	}
	os.Exit(m.Run())
}

// claude is a pretend Claude Code, whose login is a file with an email.
func claude(command string) int {
	login := filepath.Join(os.Getenv("CLAUDE_CONFIG_DIR"), "masuk")
	email, err := os.ReadFile(login)
	switch command {
	case "--version":
		// More than one line, of which Jentera reads the first.
		fmt.Println("2.1.358 (Claude Code)")
		time.Sleep(100 * time.Millisecond)
		fmt.Println("baris lain")
	case "auth status --json":
		_ = json.NewEncoder(os.Stdout).Encode(map[string]any{"loggedIn": err == nil, "authMethod": "claude.ai", "email": string(email)})
		if err != nil {
			return 1
		}
	case "auth login":
		fmt.Print("https://claude.ai/oauth/authorize?uji\nPaste code here if prompted > ")
		code, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		if code = strings.TrimSpace(code); code == "salah" {
			fmt.Fprintln(os.Stderr, "Couldn't log in: That code wasn't accepted.")
			return 1
		}
		if err := os.WriteFile(login, []byte(code), 0o600); err != nil {
			return 1
		}
	case "auth logout":
		if os.Remove(login) != nil {
			return 1
		}
	}
	return 0
}

// TestLogins uses the programs as the app does, from a computer where Jentera never was.
func TestLogins(t *testing.T) {
	home, name := t.TempDir(), "claude"
	if runtime.GOOS == "windows" { // where a program always gets the home folder of the account
		if os.Getenv("CI") == "" {
			t.Skip("needs a home folder that can be thrown away")
		}
		home, _ = os.UserHomeDir()
		name += ".exe"
	}
	bin := filepath.Join(home, ".local", "bin")
	must(t, os.MkdirAll(bin, 0o755))
	t.Setenv("HOME", home)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("SHELL", "/bin/false") // or the PATH of its settings comes first
	self, err := os.Executable()
	must(t, err)
	program, err := os.ReadFile(self)
	must(t, err)
	must(t, os.WriteFile(filepath.Join(bin, name), program, 0o755))

	control, err := agent.New(agent.Options{Dir: t.TempDir(), Secrets: noSecrets{}})
	must(t, err)
	logins := local.Logins(func(ctx context.Context, c local.Command) int { return control.Run(ctx, agent.Command(c)) })
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	at := local.Place{Provider: agent.ProviderClaude, Folder: "uji"}
	look := func(status, email string) {
		t.Helper()
		found, err := logins.Look(ctx, []local.Place{at})
		must(t, err)
		if got := found[at]; !got.Installed || got.Status != status || got.Email != email {
			t.Fatalf("%+v, want %s %s", got, status, email)
		}
	}
	login := func(code string) error {
		codes := make(chan string, 1)
		return logins.Login(ctx, at, codes, func(link string) {
			if link != "https://claude.ai/oauth/authorize?uji" {
				t.Error(link)
			}
			codes <- code + "\n"
		})
	}
	look("logged_out", "")
	if err := login("salah"); err == nil || err.Error() != "Claude Code: That code wasn't accepted." {
		t.Error(err)
	}
	look("logged_out", "")
	must(t, login("kantor@contoh.id"))
	look("logged_in", "kantor@contoh.id")
	must(t, logins.Logout(ctx, at))
	look("logged_out", "")
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

type noSecrets struct{}

func (noSecrets) Get(string) (string, error) { return "", agent.ErrNoSecret }
func (noSecrets) Set(string, string) error   { return errors.New("none are kept here") }
func (noSecrets) Delete(string) error        { return nil }
