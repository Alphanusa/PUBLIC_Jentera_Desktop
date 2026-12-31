package shell

import (
	"cmp"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/alphanusa/public_jentera_agent/windows/agent"
	"github.com/coder/websocket"

	"github.com/alphanusa/public_jentera_desktop/gateway"
	"github.com/alphanusa/public_jentera_desktop/workspace"
)

// Tabs that are not workspaces.
const (
	ComputerTab = "computer"
	SettingsTab = "settings"
)

// Agent lets workspaces control this computer; *agent.Agent does it.
type Agent interface {
	Links() []agent.Link
	Sessions() []agent.Session
	Subscribe() (<-chan struct{}, func())
	Register(ctx context.Context, address, name, description string, client *http.Client) (agent.Link, error)
	ReplaceKey(ctx context.Context, address, serverID, serverName string, client *http.Client) (agent.Link, error)
	Unregister(linkID string) error
	SetLinkEnabled(linkID string, on bool) error
	Reconnect(linkID string) error
	Output(ctx context.Context, sessionID string, after uint64) (agent.Output, error)
	Input(sessionID string, p []byte) error
	Resize(sessionID string, cols, rows int) error
	TakeOver(sessionID string) error
	Release(sessionID string) error
	Stop(sessionID string) error
	StopAll()
	Profiles() []agent.Profile
	SaveProfile(p agent.Profile) (agent.Profile, error)
	AllowProfile(id, linkID string, on bool) error
	OrderProfiles(ids []string) error
	RemoveProfile(id string) error
	LoginChanged()
	ProjectFolder() string
	SetProjectFolder(path string) error
}

// Computer is what the "Komputer ini" page shows.
type Computer struct {
	// Name is the name that the system has for this computer.
	Name string `json:"name"`
	// Problem is why no workspace can control it.
	Problem  string            `json:"problem"`
	Links    []ComputerLink    `json:"links"`
	Sessions []ComputerSession `json:"sessions"`
	// Profiles are in the order in which AI prefers them.
	Profiles []ComputerProfile `json:"profiles"`
	// Checking says that the programs are being asked who is signed in.
	Checking bool `json:"checking"`
	// SigningIn is null while no login goes on.
	SigningIn *SigningIn `json:"signing_in"`
	// ProjectFolder is where AI puts its work here, for every workspace.
	ProjectFolder string `json:"project_folder"`
	InOneDrive    bool   `json:"in_onedrive"`
}

// ComputerLink is a workspace that knows this computer. Status is one of the agent's.
type ComputerLink struct {
	Workspace string `json:"workspace"`
	Name      string `json:"name"`
	Allowed   bool   `json:"allowed"`
	Status    string `json:"status"`
	Reason    string `json:"reason"`
	// Profiles is false for a Jentera from before there were profiles. It uses the logins
	// that were on the computer already, whatever is set here.
	Profiles bool `json:"profiles"`
}

// ComputerSession is a terminal that a workspace opened here and that still runs, or that
// ended a short while ago.
type ComputerSession struct {
	ID        string    `json:"id"`
	Workspace string    `json:"workspace"`
	Name      string    `json:"name"`
	Purpose   string    `json:"purpose"`
	Directory string    `json:"directory"`
	Running   bool      `json:"running"`
	Local     bool      `json:"local"`
	Holder    string    `json:"holder"`
	StartedAt time.Time `json:"started_at"`
	Cols      int       `json:"cols"`
	Rows      int       `json:"rows"`
}

// computer returns nil where this computer can not be controlled.
func (s *Shell) computer(list []workspace.Workspace) *Computer {
	if s.o.Agent == nil {
		return nil
	}
	folder := s.o.Agent.ProjectFolder()
	c := &Computer{Name: s.o.Computer, Problem: s.o.AgentProblem, Links: []ComputerLink{}, Sessions: []ComputerSession{}, ProjectFolder: folder, InOneDrive: inOneDrive(folder)}
	owner := map[string]string{}
	s.mu.Lock()
	names := maps.Clone(s.names)
	c.Checking = s.checking
	if s.signing != nil {
		now := s.signing.SigningIn
		c.SigningIn = &now
	}
	s.mu.Unlock()
	for _, l := range s.o.Agent.Links() {
		at := slices.IndexFunc(list, func(w workspace.Workspace) bool { return sameAddress(w, l) })
		if at < 0 {
			continue
		}
		owner[l.ID] = list[at].ID
		c.Links = append(c.Links, ComputerLink{
			Workspace: list[at].ID, Name: cmp.Or(names[l.ServerID], l.ServerName), Allowed: l.Enabled && l.Status != agent.StatusRemoved, Status: l.Status, Reason: l.Reason, Profiles: l.Profiles,
		})
	}
	for _, t := range s.o.Agent.Sessions() {
		c.Sessions = append(c.Sessions, ComputerSession{
			ID: t.ID, Workspace: owner[t.LinkID], Name: t.Name, Purpose: t.Purpose, Directory: t.Directory, Running: t.Running,
			Local: t.Local, Holder: t.Holder, StartedAt: t.StartedAt, Cols: t.Cols, Rows: t.Rows,
		})
	}
	c.Profiles = s.profiles(owner)
	return c
}

// named hears what servers are called now.
func (s *Shell) named(names map[string]string) {
	s.mu.Lock()
	maps.Copy(s.names, names)
	s.mu.Unlock()
	s.tell()
}

func sameAddress(w workspace.Workspace, l agent.Link) bool {
	return w.Address != "" && strings.TrimSuffix(l.Address, "/") == w.Address
}

// Running counts the terminals of workspaces on this computer.
func (c *Computer) Running() int {
	n := 0
	if c != nil {
		for _, t := range c.Sessions {
			if t.Running {
				n++
			}
		}
	}
	return n
}

// link finds what this computer has at the server of a workspace.
func (s *Shell) link(w workspace.Workspace) (agent.Link, bool) {
	links := s.o.Agent.Links()
	at := slices.IndexFunc(links, func(l agent.Link) bool { return sameAddress(w, l) && l.Status != agent.StatusRemoved })
	if at < 0 {
		return agent.Link{}, false
	}
	return links[at], true
}

// Errors for the person at this computer.
var (
	errSignedOut  = errors.New("Login dulu ke workspace itu")
	errForbidden  = errors.New("Akunmu di workspace itu tidak punya izin menambah komputer. Minta admin memberi izin itu, lalu coba lagi")
	errComputer   = errors.New("Isi nama komputer")
	errDifferent  = errors.New("Jentera tidak bisa dihubungi. Cek koneksimu, lalu coba lagi")
	errNotAllowed = errors.New("Workspace itu belum diizinkan")
)

// nameTaken says that the server already has a computer with this name.
type nameTaken struct{ replaceable bool }

func (nameTaken) Error() string { return "Nama itu sudah dipakai di workspace ini. Pakai nama lain" }

func (s *Shell) signedIn(id string) (workspace.Workspace, *gateway.Gateway, error) {
	w, ok := s.o.Store.Get(id)
	if !ok || id == workspace.LocalID || s.o.Agent == nil {
		return w, nil, errUnknown
	}
	gate, err := s.gateOf(id)
	if err == nil && !gate.State().SignedIn {
		err = errSignedOut
	}
	return w, gate, err
}

// Describe returns the name and description that this computer has in a workspace.
func (s *Shell) Describe(ctx context.Context, id string) (name, description string, err error) {
	w, gate, err := s.signedIn(id)
	if err != nil {
		return "", "", err
	}
	link, ok := s.link(w)
	if !ok {
		return s.o.Computer, "", nil
	}
	var known struct{ Name, Description string }
	if err := gate.Call(ctx, http.MethodGet, "/v1/servers/"+link.ServerID, nil, &known); err != nil {
		return "", "", s.explain(err)
	}
	return known.Name, known.Description, nil
}

// Allow lets a workspace control this computer. With replace it takes over the entry of a
// computer that has this name but is not connected, such as this one before a reinstall.
func (s *Shell) Allow(ctx context.Context, id, name, description string, replace bool) error {
	w, gate, err := s.signedIn(id)
	if err != nil {
		return err
	}
	if s.o.AgentProblem != "" {
		return errors.New(s.o.AgentProblem)
	}
	if name = strings.TrimSpace(name); name == "" {
		return errComputer
	}
	description = strings.TrimSpace(description)
	link, known := s.link(w)
	switch {
	case known:
		err = gate.Call(ctx, http.MethodPatch, "/v1/servers/"+link.ServerID, map[string]string{"name": name, "description": description}, nil)
	case replace:
		var old gateway.Server
		if old, err = s.namesake(ctx, gate, name); err == nil {
			link, err = s.o.Agent.ReplaceKey(ctx, w.Address, old.ID, name, gate.Client())
		}
	default:
		link, err = s.o.Agent.Register(ctx, w.Address, name, description, gate.Client())
	}
	if err != nil {
		err = s.explain(err)
		if taken := (nameTaken{}); errors.As(err, &taken) && !known {
			_, missing := s.namesake(ctx, gate, name)
			return nameTaken{replaceable: missing == nil}
		}
		return err
	}
	return s.o.Agent.SetLinkEnabled(link.ID, true)
}

// Describing changes what a workspace calls this computer.
func (s *Shell) Describing(ctx context.Context, id, name, description string) error {
	w, _, err := s.signedIn(id)
	if err != nil {
		return err
	}
	if link, ok := s.link(w); !ok || !link.Enabled {
		return errNotAllowed
	}
	return s.Allow(ctx, id, name, description, false)
}

// namesake finds a computer with this name that is not connected now.
func (s *Shell) namesake(ctx context.Context, gate *gateway.Gateway, name string) (gateway.Server, error) {
	var list []gateway.Server
	if err := gate.Call(ctx, http.MethodGet, "/v1/servers", nil, &list); err != nil {
		return gateway.Server{}, err
	}
	at := slices.IndexFunc(list, func(r gateway.Server) bool {
		return r.Name == name && r.Agent && r.Platform == s.o.System && r.Status != "connected"
	})
	if at < 0 {
		return gateway.Server{}, nameTaken{}
	}
	return list[at], nil
}

// explain turns a refusal into a sentence.
func (s *Shell) explain(err error) error {
	code, message := "", ""
	var refused *gateway.Refusal
	var denied *agent.APIError
	switch {
	case errors.As(err, &refused):
		code, message = refused.Code, refused.Message
	case errors.As(err, &denied):
		code, message = denied.Code, denied.Message
	case errors.Is(err, agent.ErrElevated), errors.As(err, &nameTaken{}):
		return err
	default:
		s.o.Log.Error("changing the access to this computer failed", "error", err)
		return errDifferent
	}
	switch code {
	case "forbidden":
		return errForbidden
	case "name_taken":
		return nameTaken{}
	case "unauthenticated":
		return errSignedOut
	}
	if message == "" {
		return errDifferent
	}
	return errors.New(message)
}

// Forbid ends the access of a workspace and stops its terminals here.
func (s *Shell) Forbid(id string) error {
	w, ok := s.o.Store.Get(id)
	if !ok || s.o.Agent == nil {
		return errUnknown
	}
	link, ok := s.link(w)
	if !ok {
		return nil
	}
	running := func() []agent.Session {
		return slices.DeleteFunc(s.o.Agent.Sessions(), func(t agent.Session) bool { return t.LinkID != link.ID || !t.Running })
	}
	stop := func() error {
		var err error
		for _, t := range running() {
			err = errors.Join(err, ignoreEnded(s.o.Agent.Stop(t.ID)))
		}
		return err
	}
	// First while the workspace is still connected, so it hears that they ended, and then
	// whatever it opened in the meantime.
	err := stop()
	for range 50 {
		if len(running()) == 0 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	return errors.Join(err, s.o.Agent.SetLinkEnabled(link.ID, false), stop())
}

func ignoreEnded(err error) error {
	if errors.Is(err, agent.ErrEnded) || errors.Is(err, agent.ErrNotFound) {
		return nil
	}
	return err
}

// forget removes this computer's side of a workspace that is being deleted.
func (s *Shell) forget(w workspace.Workspace) {
	if s.o.Agent == nil {
		return
	}
	for _, l := range s.o.Agent.Links() {
		if sameAddress(w, l) {
			if err := s.o.Agent.Unregister(l.ID); err != nil {
				s.o.Log.Error("forgetting the access of a workspace failed", "workspace", w.ID, "error", err)
			}
		}
	}
}

// StopAll stops the terminals of every workspace on this computer.
func (s *Shell) StopAll() {
	if s.o.Agent != nil {
		s.o.Agent.StopAll()
	}
}

// interrupt presses Ctrl+C. Control stays with whoever had it.
func (s *Shell) interrupt(id string) error {
	mine := slices.ContainsFunc(s.o.Agent.Sessions(), func(t agent.Session) bool { return t.ID == id && t.Local })
	if !mine {
		if err := s.o.Agent.TakeOver(id); err != nil {
			return err
		}
	}
	err := s.o.Agent.Input(id, []byte{3})
	if !mine {
		err = errors.Join(err, s.o.Agent.Release(id))
	}
	return err
}

func (s *Shell) followAgent() {
	if s.o.Agent == nil {
		return
	}
	changes, stop := s.o.Agent.Subscribe()
	s.unsubscribe = stop
	done := s.done
	go func() {
		for {
			select {
			case <-changes:
				s.tell()
			case <-done:
				return
			}
		}
	}()
}

func (s *Shell) computerRoutes(mux *http.ServeMux) {
	if s.o.Agent == nil {
		return
	}
	mux.HandleFunc("GET /api/computer/links/{id}", func(w http.ResponseWriter, r *http.Request) {
		name, description, err := s.Describe(r.Context(), r.PathValue("id"))
		if err != nil {
			reply(w, err)
			return
		}
		risks := s.o.Risks(r.Context())
		gateway.WriteJSON(w, http.StatusOK, map[string]any{"name": name, "description": description, "admin": risks.Admin, "docker": risks.Docker})
	})
	type input struct {
		Name, Description string
		Replace           bool
	}
	mux.HandleFunc("PUT /api/computer/links/{id}", func(w http.ResponseWriter, r *http.Request) {
		if in, ok := body[input](w, r); ok {
			reply(w, s.Allow(r.Context(), r.PathValue("id"), in.Name, in.Description, in.Replace))
		}
	})
	mux.HandleFunc("PATCH /api/computer/links/{id}", func(w http.ResponseWriter, r *http.Request) {
		if in, ok := body[input](w, r); ok {
			reply(w, s.Describing(r.Context(), r.PathValue("id"), in.Name, in.Description))
		}
	})
	mux.HandleFunc("DELETE /api/computer/links/{id}", func(w http.ResponseWriter, r *http.Request) {
		reply(w, s.Forbid(r.PathValue("id")))
	})
	mux.HandleFunc("POST /api/computer/links/{id}/reconnect", func(w http.ResponseWriter, r *http.Request) {
		err := errUnknown
		if space, ok := s.o.Store.Get(r.PathValue("id")); ok {
			if link, ok := s.link(space); ok {
				err = s.o.Agent.Reconnect(link.ID)
			}
		}
		reply(w, err)
	})
	mux.HandleFunc("POST /api/computer/project-folder", func(w http.ResponseWriter, _ *http.Request) {
		reply(w, s.PickProjectFolder())
	})
	mux.HandleFunc("DELETE /api/computer/sessions", func(w http.ResponseWriter, _ *http.Request) {
		s.StopAll()
		reply(w, nil)
	})
	for action, do := range map[string]func(string) error{
		"take": s.o.Agent.TakeOver, "release": s.o.Agent.Release, "interrupt": s.interrupt, "stop": s.o.Agent.Stop,
	} {
		mux.HandleFunc("POST /api/computer/sessions/{id}/"+action, func(w http.ResponseWriter, r *http.Request) {
			reply(w, ignoreEnded(do(r.PathValue("id"))))
		})
	}
	mux.HandleFunc("GET /api/computer/sessions/{id}/terminal", s.serveTerminal)
	s.profileRoutes(mux)
}

// serveTerminal streams the output of a terminal and takes what the user types. Every
// binary message starts with the offset of its first byte and the end of the output so
// far, both as 8 bytes. The message {"type":"ended"} is the last one.
func (s *Shell) serveTerminal(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	socket, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer func() { _ = socket.CloseNow() }()
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	go func() {
		defer cancel()
		for {
			kind, data, err := socket.Read(ctx)
			if err != nil {
				return
			}
			// Whoever loses control sees that in the state, so an error here says nothing new.
			if kind == websocket.MessageBinary {
				_ = s.o.Agent.Input(id, data)
				continue
			}
			var size struct{ Cols, Rows int }
			if json.Unmarshal(data, &size) == nil {
				_ = s.o.Agent.Resize(id, size.Cols, size.Rows)
			}
		}
	}()
	next := uint64(0)
	for {
		out, err := s.o.Agent.Output(ctx, id, next)
		if errors.Is(err, agent.ErrNotFound) {
			_ = socket.Close(4404, "gone")
			return
		}
		if err != nil {
			return
		}
		if len(out.Data) > 0 {
			message := binary.BigEndian.AppendUint64(nil, out.Offset)
			message = binary.BigEndian.AppendUint64(message, out.End)
			if socket.Write(ctx, websocket.MessageBinary, append(message, out.Data...)) != nil {
				return
			}
		}
		next = out.Offset + uint64(len(out.Data))
		if out.Ended && next >= out.End {
			_ = socket.Write(ctx, websocket.MessageText, []byte(`{"type":"ended"}`))
			_ = socket.Close(websocket.StatusNormalClosure, "")
			return
		}
	}
}
