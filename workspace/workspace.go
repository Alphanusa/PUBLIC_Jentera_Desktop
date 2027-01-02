// Package workspace keeps the workspaces that this app knows: the Local one, and one for
// every Jentera server that the user added. Logins are not here but in the system's keyring.
package workspace

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

// LocalID is the id of the workspace that runs inside this app.
const LocalID = "local"

// Colors are the names that the colours of added workspaces go through, in this order.
// The shell knows their values. The Local workspace is gray.
var Colors = []string{"teal", "blue", "green", "amber", "red"}

// Workspace is one entry of the list. Address is empty for the Local one.
type Workspace struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Color   string `json:"color"`
	Address string `json:"address"`
	// Port is where the app serves this workspace's screens. It stays the same, because
	// the browser engine keeps settings such as dark mode per port.
	Port int `json:"port"`
}

// Settings belong to the app, not to a workspace.
type Settings struct {
	Notifications bool `json:"notifications"`
	// AgentDone tells of an AI that finished its work or failed at it. Notifications is for
	// everything else.
	AgentDone bool `json:"agent_done"`
	// KeepRunning leaves the app in the tray when its window closes.
	KeepRunning bool `json:"keep_running"`
	// Theme is "system", "light", or "dark", for every workspace.
	Theme string `json:"theme"`
	// Editor is the program that opens files of servers, or "" for the best one found.
	Editor string `json:"editor"`
}

type file struct {
	ShellPort  int         `json:"shell_port"`
	Workspaces []Workspace `json:"workspaces"`
	Settings   Settings    `json:"settings"`
}

// Store is the file that holds the list.
type Store struct {
	path string
	mu   sync.Mutex
	data file
}

// Open reads the file, or starts with only the Local workspace when there is none.
func Open(path string) (*Store, error) {
	s := &Store{path: path, data: file{Settings: Settings{Notifications: true, AgentDone: true, KeepRunning: true, Theme: "system"}}}
	raw, err := os.ReadFile(path)
	if err == nil {
		err = json.Unmarshal(raw, &s.data)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if !slices.ContainsFunc(s.data.Workspaces, func(w Workspace) bool { return w.ID == LocalID }) {
		s.data.Workspaces = slices.Insert(s.data.Workspaces, 0, Workspace{ID: LocalID, Name: "Lokal", Color: "gray"})
	}
	return s, nil
}

// List returns every workspace, the Local one first.
func (s *Store) List() []Workspace {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.data.Workspaces)
}

// Settings returns the app's settings.
func (s *Store) Settings() Settings {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.data.Settings
}

// SetSettings replaces the app's settings.
func (s *Store) SetSettings(v Settings) error {
	return s.change(func(f *file) error { f.Settings = v; return nil })
}

// ShellPort is the port that the app's own bar had the last time.
func (s *Store) ShellPort() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.data.ShellPort
}

// SetShellPort remembers the port of the app's own bar.
func (s *Store) SetShellPort(port int) error {
	return s.change(func(f *file) error { f.ShellPort = port; return nil })
}

// Errors for the person who fills in the form.
var (
	ErrExists  = errors.New("Workspace dengan alamat itu sudah ada")
	ErrUnknown = errors.New("Workspace itu tidak ada")
	ErrLocal   = errors.New("Workspace Lokal tidak bisa dihapus")
)

// Get returns the workspace with an id.
func (s *Store) Get(id string) (Workspace, bool) {
	for _, w := range s.List() {
		if w.ID == id {
			return w, true
		}
	}
	return Workspace{}, false
}

// Put adds w, or replaces the one with its id.
func (s *Store) Put(w Workspace) error {
	return s.change(func(f *file) error {
		if slices.ContainsFunc(f.Workspaces, func(o Workspace) bool { return o.ID != w.ID && o.Address == w.Address }) {
			return ErrExists
		}
		at := slices.IndexFunc(f.Workspaces, func(o Workspace) bool { return o.ID == w.ID })
		if at < 0 {
			f.Workspaces = append(f.Workspaces, w)
		} else {
			f.Workspaces[at] = w
		}
		return nil
	})
}

// Remove deletes a workspace from the list.
func (s *Store) Remove(id string) error {
	return s.change(func(f *file) error {
		if id == LocalID {
			return ErrLocal
		}
		before := len(f.Workspaces)
		f.Workspaces = slices.DeleteFunc(f.Workspaces, func(w Workspace) bool { return w.ID == id })
		if len(f.Workspaces) == before {
			return ErrUnknown
		}
		return nil
	})
}

// change applies f and writes the file whole, so a crash leaves the old or the new one.
func (s *Store) change(f func(*file) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.data
	next.Workspaces = slices.Clone(s.data.Workspaces)
	if err := f(&next); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	temporary := s.path + ".baru"
	if err := os.WriteFile(temporary, raw, 0o600); err != nil {
		return err
	}
	if err := os.Rename(temporary, s.path); err != nil {
		return err
	}
	s.data = next
	return nil
}

// ParseAddress returns the origin of a Jentera server from what a person typed, such as
// "jentera.contoh.id". The login travels to it, so plain HTTP is only for addresses that
// do not cross the internet: this computer, private networks, and VPNs.
func ParseAddress(typed string) (string, error) {
	typed = strings.TrimSpace(typed)
	if typed == "" {
		return "", errors.New("Isi alamat Jentera")
	}
	if !strings.Contains(typed, "://") {
		typed = "https://" + typed
	}
	u, err := url.Parse(typed)
	if err != nil || u.Hostname() == "" || u.User != nil {
		return "", errors.New("Alamat itu tidak valid")
	}
	switch u.Scheme {
	case "https":
	case "http":
		if !private(u.Hostname()) {
			return "", errors.New("Alamat http:// hanya boleh untuk jaringan lokal atau VPN. Pakai https://")
		}
	default:
		return "", errors.New("Alamat harus diawali https://")
	}
	return u.Scheme + "://" + strings.ToLower(u.Host), nil
}

// vpn is the range that Tailscale and similar VPNs hand out.
var vpn = netip.MustParsePrefix("100.64.0.0/10")

func private(host string) bool {
	if host == "localhost" {
		return true
	}
	address, err := netip.ParseAddr(host)
	return err == nil && (address.IsLoopback() || address.IsPrivate() || vpn.Contains(address))
}
