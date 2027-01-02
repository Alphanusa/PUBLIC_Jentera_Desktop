// Package shell is the app around the workspaces: it starts a gateway for each, serves the
// bar with their tabs, and keeps the bar, the tray, and the notifications up to date.
package shell

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/alphanusa/public_jentera_agent/windows/agent"

	"github.com/alphanusa/public_jentera_desktop/editor"
	"github.com/alphanusa/public_jentera_desktop/gateway"
	"github.com/alphanusa/public_jentera_desktop/workspace"
)

// Native is what only the desktop can do.
type Native interface {
	OpenBrowser(address string) error
	// ShowWindow brings the window to the front, also out of the tray.
	ShowWindow()
	// Window does one of "minimise", "maximise", "close", and "quit", which ends the app.
	Window(action string)
	// Focused reports whether the user is looking at the window.
	Focused() bool
	Notify(n Notification)
	Autostart() bool
	SetAutostart(on bool) error
	// PickFolder lets the user choose a folder, and returns "" when they do not.
	PickFolder(title, start string) (string, error)
	// PickProgram lets the user choose a program in the same way.
	PickProgram(title string) (string, error)
}

// Notification is a message outside the window. A click opens Path in Workspace.
type Notification struct {
	Title, Body, Workspace, Path string
	// Kind is a PushKind of the API, or empty for what only this app tells.
	Kind string
}

// Options are the parts that the app is made of.
type Options struct {
	Store   *workspace.Store
	Secrets gateway.Secrets
	Native  Native
	// Bar is the built bar, and Screens the built web app.
	Bar, Screens fs.FS
	// Local reaches the Jentera inside this app, and LocalProblem says why there is none.
	Local        http.RoundTripper
	LocalProblem string
	// Agent is nil where this computer can not be controlled, and AgentProblem says what
	// keeps it from working. Computer is the name of this computer.
	Agent        Agent
	AgentProblem string
	Computer     string
	// Logins is nil where the logins of AI programs can not be looked at.
	Logins Logins
	// Risks looks for ways to administrator rights here without a question to the user.
	Risks func(context.Context) agent.Risks
	// EditDir holds copies of files of servers while they are open in an editor.
	EditDir string
	// Releases is the address that says which version is the newest.
	Releases string
	Device   string
	// System is the name of the operating system, as in runtime.GOOS.
	System  string
	Version string
	Log     *slog.Logger
}

// Shell is the running app.
type Shell struct {
	o         Options
	guard     *gateway.Guard
	transport http.RoundTripper
	listener  net.Listener
	server    *http.Server
	port      int

	mu        sync.Mutex
	gates     map[string]*gateway.Gateway
	adding    *adding
	active    string
	maximised bool
	listeners map[chan struct{}]bool
	orders    map[chan struct{}][]Order
	onChange  []func(State)

	// names are the present names of servers, by id. This computer is one of them.
	names map[string]string

	// logins are what the AI programs said last, and signing is the login that goes on.
	logins   map[Place]Login
	checking bool
	signing  *signing

	done        chan struct{}
	unsubscribe func()
}

// adding is a workspace that is not kept until its first login.
type adding struct {
	workspace.Workspace
	gate *gateway.Gateway
}

// Start opens every workspace.
func Start(o Options) (*Shell, error) {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.MaxIdleConnsPerHost = 8
	s := &Shell{
		o: o, guard: gateway.NewGuard(), transport: transport, active: workspace.LocalID,
		gates: map[string]*gateway.Gateway{}, listeners: map[chan struct{}]bool{}, orders: map[chan struct{}][]Order{},
		names: map[string]string{}, done: make(chan struct{}),
	}
	var err error
	if s.listener, s.port, err = gateway.Listen(o.Store.ShellPort()); err != nil {
		return nil, fmt.Errorf("opening a port: %w", err)
	}
	if s.port != o.Store.ShellPort() {
		if err := o.Store.SetShellPort(s.port); err != nil {
			o.Log.Error("saving the port failed", "error", err)
		}
	}
	for _, w := range o.Store.List() {
		gate, err := s.gate(w)
		if err != nil {
			s.Close()
			return nil, fmt.Errorf("workspace %s: %w", w.Name, err)
		}
		s.mu.Lock()
		s.gates[w.ID] = gate
		s.mu.Unlock()
		if w.Port != gate.Port() {
			w.Port = gate.Port()
			if err := o.Store.Put(w); err != nil {
				o.Log.Error("saving the port failed", "error", err)
			}
		}
	}
	s.followAgent()
	s.server = &http.Server{Handler: s.handler(), ReadHeaderTimeout: 10 * time.Second, ErrorLog: slog.NewLogLogger(o.Log.Handler(), slog.LevelDebug)}
	go func() { _ = s.server.Serve(s.listener) }()
	return s, nil
}

// Close stops serving. Logins and settings stay.
func (s *Shell) Close() {
	if s.server != nil {
		_ = s.server.Close()
	}
	_ = s.listener.Close()
	if s.unsubscribe != nil {
		s.unsubscribe()
	}
	close(s.done)
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, gate := range s.gates {
		gate.Close()
	}
	if s.adding != nil {
		s.adding.gate.Close()
	}
}

func (s *Shell) origin() string { return fmt.Sprintf("http://127.0.0.1:%d", s.port) }

// Address is what the window opens. It has the key, so it is not for logs.
func (s *Shell) Address() string { return s.origin() + "/?" + s.guard.Query() }

// gate starts serving a workspace.
func (s *Shell) gate(w workspace.Workspace) (*gateway.Gateway, error) {
	o := gateway.Options{
		ID: w.ID, Port: w.Port, Address: w.Address, Transport: s.transport,
		Screens: s.o.Screens, Guard: s.guard, Secrets: s.o.Secrets, Device: s.o.Device,
		Shell:       s.origin,
		Theme:       func() string { return s.o.Store.Settings().Theme },
		SetTheme:    s.setTheme,
		OpenBrowser: s.openBrowser,
		Changed:     func() { s.changed(w.ID) },
		Returned:    s.o.Native.ShowWindow,
		Asked:       func(list []gateway.Approval) { s.notify(w.ID, list) },
		Wanted:      func(list []gateway.Access) { s.wanted(w.ID, list) },
		Noticed:     func(n gateway.Notice) { s.noticed(w.ID, n) },
		Servers:     s.named,
		Editing:     s.editing(w.ID),
		Log:         s.o.Log,
	}
	if w.ID == workspace.LocalID {
		o.NoLogin, o.Address, o.Transport = true, "http://lokal", s.o.Local
		if o.Transport == nil {
			o.Transport = broken(s.o.LocalProblem)
		}
	}
	return gateway.Start(o)
}

// broken answers every request with the reason why the Local workspace does not work.
type broken string

func (b broken) RoundTrip(r *http.Request) (*http.Response, error) {
	w := &recorder{header: http.Header{}}
	gateway.WriteError(w, http.StatusServiceUnavailable, "local_unavailable", string(b))
	return w.response(r), nil
}

// openBrowser opens web pages only. The address can come from a server, and the system
// would start any program that is registered for another scheme.
func (s *Shell) openBrowser(address string) error {
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "https" && u.Scheme != "http" || u.Host == "" {
		return errors.New("not a web address")
	}
	return s.o.Native.OpenBrowser(u.String())
}

func (s *Shell) setTheme(mode string) {
	settings := s.o.Store.Settings()
	settings.Theme = mode
	if err := s.o.Store.SetSettings(settings); err != nil {
		s.o.Log.Error("saving the theme failed", "error", err)
	}
	s.tell()
}

// Errors for the person who uses the bar.
var (
	errName    = errors.New("Isi nama workspace")
	errLong    = errors.New("Nama workspace paling panjang 40 karakter")
	errUnknown = errors.New("Workspace itu tidak ada")
)

func cleanName(name string) (string, error) {
	name = strings.Join(strings.Fields(name), " ")
	switch {
	case name == "":
		return "", errName
	case len([]rune(name)) > 40:
		return "", errLong
	}
	return name, nil
}

// Add checks the address and opens the browser to sign in. The workspace is kept once
// that login succeeds.
func (s *Shell) Add(ctx context.Context, address, name string) error {
	address, err := workspace.ParseAddress(address)
	if err != nil {
		return err
	}
	if name, err = cleanName(name); err != nil {
		return err
	}
	list := s.o.Store.List()
	for _, w := range list {
		if w.Address == address {
			return workspace.ErrExists
		}
	}
	if _, err := gateway.Probe(ctx, s.transport, address); err != nil {
		s.o.Log.Warn("that address is no usable Jentera", "error", err)
		for _, known := range []error{gateway.ErrNotJentera, gateway.ErrServerOld, gateway.ErrAppOld} {
			if errors.Is(err, known) {
				return known
			}
		}
		return gateway.ErrUnreachable
	}
	id := make([]byte, 8)
	_, _ = rand.Read(id)
	a := &adding{Workspace: workspace.Workspace{ID: hex.EncodeToString(id), Name: name, Address: address, Color: freeColor(list)}}
	if a.gate, err = s.gate(a.Workspace); err != nil {
		return err
	}
	a.Port = a.gate.Port()
	s.CancelAdding()
	s.mu.Lock()
	s.adding = a
	s.mu.Unlock()
	return a.gate.SignIn()
}

// freeColor picks the colour that the fewest workspaces have.
func freeColor(list []workspace.Workspace) string {
	used := map[string]int{}
	for _, w := range list {
		used[w.Color]++
	}
	best := workspace.Colors[0]
	for _, c := range workspace.Colors {
		if used[c] < used[best] {
			best = c
		}
	}
	return best
}

// CancelAdding forgets the workspace that waits for its first login.
func (s *Shell) CancelAdding() {
	s.mu.Lock()
	a := s.adding
	s.adding = nil
	s.mu.Unlock()
	if a != nil {
		a.gate.Close()
		s.tell()
	}
}

// changed hears of every change in a workspace.
func (s *Shell) changed(id string) {
	s.mu.Lock()
	a := s.adding
	kept := a != nil && a.ID == id && a.gate.State().SignedIn
	if kept {
		s.adding, s.gates[id], s.active = nil, a.gate, id
	}
	s.mu.Unlock()
	if kept {
		if err := s.o.Store.Put(a.Workspace); err != nil {
			s.o.Log.Error("saving the workspace failed", "error", err)
		}
	}
	s.tell()
}

// Rename changes the name in the workspace picker.
func (s *Shell) Rename(id, name string) error {
	w, ok := s.o.Store.Get(id)
	if !ok {
		return errUnknown
	}
	name, err := cleanName(name)
	if err != nil {
		return err
	}
	w.Name = name
	if err := s.o.Store.Put(w); err != nil {
		return err
	}
	s.tell()
	return nil
}

// Remove signs out and forgets the workspace. Its data stays at its server.
func (s *Shell) Remove(ctx context.Context, id string) error {
	w, _ := s.o.Store.Get(id)
	if err := s.o.Store.Remove(id); err != nil {
		return err
	}
	s.forget(w)
	s.mu.Lock()
	gate := s.gates[id]
	delete(s.gates, id)
	if s.active == id {
		s.active = workspace.LocalID
	}
	s.mu.Unlock()
	s.tell()
	gate.SignOut(ctx)
	gate.Close()
	if err := os.RemoveAll(filepath.Join(s.o.EditDir, id)); err != nil {
		s.o.Log.Error("deleting copies of files failed", "error", err)
	}
	return nil
}

func (s *Shell) gateOf(id string) (*gateway.Gateway, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.adding != nil && s.adding.ID == id {
		return s.adding.gate, nil
	}
	if gate := s.gates[id]; gate != nil {
		return gate, nil
	}
	return nil, errUnknown
}

// Activate tells which workspace or page the user looks at.
func (s *Shell) Activate(id string) error {
	s.mu.Lock()
	_, ok := s.gates[id]
	ok = ok || id == SettingsTab || id == ComputerTab && s.o.Agent != nil
	if ok {
		s.active = id
	}
	s.mu.Unlock()
	if !ok {
		return errUnknown
	}
	s.tell()
	return nil
}

// Open shows the window with a page of a workspace.
func (s *Shell) Open(id, path string) {
	if s.Activate(id) == nil && path != "" {
		s.order(Order{Workspace: id, Path: path})
	}
	s.o.Native.ShowWindow()
}

// Ask shows the window with a question: "allow" or "forbid" a workspace, "stop" all
// terminals on this computer, or "quit".
func (s *Shell) Ask(dialog, id string) {
	if dialog != "quit" {
		_ = s.Activate(ComputerTab)
	}
	s.order(Order{Workspace: id, Dialog: dialog})
	s.o.Native.ShowWindow()
}

// Quit ends the app, after a question when that stops terminals on this computer, or leaves
// an editor with a file that no longer goes back to its server.
func (s *Shell) Quit() {
	state := s.State()
	if state.Computer.Running() > 0 || slices.ContainsFunc(state.Workspaces, func(v View) bool { return v.Editing > 0 }) {
		s.Ask("quit", "")
		return
	}
	s.o.Native.Window("quit")
}

// Closed says what closing the window does: keep the app in the tray, or quit.
func (s *Shell) Closed() (keep bool) { return s.o.Store.Settings().KeepRunning }

// SetMaximised tells the bar which button to show.
func (s *Shell) SetMaximised(on bool) {
	s.mu.Lock()
	same := s.maximised == on
	s.maximised = on
	s.mu.Unlock()
	if !same {
		s.tell()
	}
}

// SetSettings changes the app's settings.
func (s *Shell) SetSettings(v Settings) error {
	settings := s.o.Store.Settings()
	if v.Editor != settings.Editor && v.Editor != "" {
		if err := editor.Check(v.Editor); err != nil {
			return err
		}
	}
	settings.Notifications, settings.AgentDone, settings.KeepRunning, settings.Editor = v.Notifications, v.AgentDone, v.KeepRunning, v.Editor
	if err := s.o.Store.SetSettings(settings); err != nil {
		return err
	}
	if v.Autostart != s.o.Native.Autostart() {
		if err := s.o.Native.SetAutostart(v.Autostart); err != nil {
			s.o.Log.Error("changing autostart failed", "error", err)
			return errors.New("Pengaturan buka otomatis tidak bisa diubah di komputer ini")
		}
	}
	s.tell()
	return nil
}

// notify tells the user about waiting approvals. The
// command stays out, because notifications can show on a locked screen.
func (s *Shell) notify(id string, list []gateway.Approval) {
	w, ok := s.o.Store.Get(id)
	if !ok {
		return
	}
	n := Notification{Title: "Izin sudo menunggu di " + w.Name, Workspace: id, Path: "/izin"}
	if len(list) == 1 {
		n.Body, n.Path = list[0].Server.Name, "/izin?id="+url.QueryEscape(list[0].ID)
	} else {
		n.Body = fmt.Sprintf("%d permintaan", len(list))
	}
	s.Tell(n)
}

// wanted tells the user about AI apps that ask for more access. The reason that the AI
// gives stays out: a locked screen would show it without the rest of the request.
func (s *Shell) wanted(id string, list []gateway.Access) {
	w, ok := s.o.Store.Get(id)
	if !ok {
		return
	}
	n := Notification{Title: "Permintaan akses dari AI di " + w.Name, Body: fmt.Sprintf("%d permintaan", len(list)), Workspace: id, Path: "/izin"}
	if len(list) == 1 {
		n.Body = wish(list[0])
	}
	s.Tell(n)
}

// noticed passes on what the server of a workspace tells the user.
func (s *Shell) noticed(id string, n gateway.Notice) {
	if w, ok := s.o.Store.Get(id); ok {
		s.Tell(Notification{Kind: n.Kind, Title: brief(n.Title) + " di " + w.Name, Body: brief(n.Body), Workspace: id, Path: n.Path})
	}
}

func wish(a gateway.Access) string {
	text := brief(a.Connection.Name) + " meminta akses "
	if a.Kind == "handover" {
		text = brief(a.Connection.Name) + " meminta kendali "
	}
	switch {
	case a.Session != nil:
		return text + "sesi " + brief(a.Session.Name)
	case a.Server != nil:
		return text + "server " + brief(a.Server.Name)
	case a.TaskList != nil:
		return text + "daftar tugas " + brief(a.TaskList.Name)
	case a.Folder != nil:
		return text + "folder " + brief(*a.Folder)
	}
	return strings.TrimSpace(text)
}

// brief is a name that an AI may have chosen, on one line and not too long.
func brief(name string) string {
	runes := []rune(strings.Join(strings.FieldsFunc(name, func(r rune) bool { return r != ' ' && !unicode.IsPrint(r) }), " "))
	if len(runes) > 80 {
		return string(runes[:79]) + "…"
	}
	return string(runes)
}

// Tell shows a notification, unless the user turned its kind off or is looking at its workspace.
func (s *Shell) Tell(n Notification) {
	s.mu.Lock()
	looking := s.active == n.Workspace && s.o.Native.Focused()
	s.mu.Unlock()
	settings := s.o.Store.Settings()
	on := settings.Notifications
	if n.Kind == "agent_done" || n.Kind == "agent_failed" {
		on = settings.AgentDone
	}
	if !looking && on {
		s.o.Native.Notify(n)
	}
}
