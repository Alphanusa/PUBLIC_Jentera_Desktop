package shell

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/alphanusa/public_jentera_desktop/editor"
	"github.com/alphanusa/public_jentera_desktop/gateway"
)

// State is everything that the bar shows.
type State struct {
	Workspaces []View `json:"workspaces"`
	Adding     *View  `json:"adding"`
	// Computer is null where this computer can not be controlled.
	Computer *Computer `json:"computer"`
	// Active is the id of a workspace, ComputerTab, or SettingsTab.
	Active    string   `json:"active"`
	Theme     string   `json:"theme"`
	Maximised bool     `json:"maximised"`
	System    string   `json:"system"`
	Version   string   `json:"version"`
	Settings  Settings `json:"settings"`
	// Editors are the ones that were found on this computer, the best first.
	Editors []editor.Editor `json:"editors"`
}

// Settings are the choices about the app itself.
type Settings struct {
	Notifications bool `json:"notifications"`
	AgentDone     bool `json:"agent_done"`
	Autostart     bool `json:"autostart"`
	KeepRunning   bool `json:"keep_running"`
	// Editor is the program for files of servers, or "" for the best one that was found.
	Editor string `json:"editor"`
}

// View is one workspace on the bar.
type View struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Color string `json:"color"`
	// Host is the address without its scheme, empty for the Local workspace.
	Host string `json:"host"`
	// Origin is where the screens are served.
	Origin string `json:"origin"`
	gateway.State
}

// Order makes the bar show a page of a workspace, or a question about it (see Ask).
type Order struct {
	Workspace string `json:"workspace"`
	Path      string `json:"path"`
	Dialog    string `json:"dialog"`
}

// State returns what the bar shows now.
func (s *Shell) State() State {
	stored := s.o.Store.Settings()
	state := State{
		Theme: stored.Theme, System: s.o.System, Version: s.o.Version,
		Settings: Settings{Notifications: stored.Notifications, AgentDone: stored.AgentDone, Autostart: s.o.Native.Autostart(), KeepRunning: stored.KeepRunning, Editor: stored.Editor},
		Editors:  editor.Find(),
	}
	list := s.o.Store.List()
	state.Computer = s.computer(list)
	s.mu.Lock()
	defer s.mu.Unlock()
	state.Active, state.Maximised = s.active, s.maximised
	for _, w := range list {
		// Missing while it is being added or removed.
		if gate := s.gates[w.ID]; gate != nil {
			state.Workspaces = append(state.Workspaces, view(w.ID, w.Name, w.Color, w.Address, gate))
		}
	}
	if a := s.adding; a != nil {
		v := view(a.ID, a.Name, a.Color, a.Address, a.gate)
		state.Adding = &v
	}
	return state
}

func view(id, name, color, address string, gate *gateway.Gateway) View {
	v := View{ID: id, Name: name, Color: color, Origin: gate.Origin(), State: gate.State()}
	if u, err := url.Parse(address); err == nil {
		v.Host = u.Host
	}
	return v
}

// OnChange calls f with every new state, for the tray.
func (s *Shell) OnChange(f func(State)) {
	s.mu.Lock()
	s.onChange = append(s.onChange, f)
	s.mu.Unlock()
	f(s.State())
}

// tell wakes everyone who shows the state.
func (s *Shell) tell() {
	s.mu.Lock()
	for wake := range s.listeners {
		poke(wake)
	}
	hears := s.onChange
	s.mu.Unlock()
	if len(hears) == 0 {
		return
	}
	state := s.State()
	for _, f := range hears {
		f(state)
	}
}

func (s *Shell) order(o Order) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for wake := range s.listeners {
		s.orders[wake] = append(s.orders[wake], o)
		poke(wake)
	}
}

func poke(wake chan struct{}) {
	select {
	case wake <- struct{}{}:
	default:
	}
}

func (s *Shell) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/events", s.serveEvents)
	mux.HandleFunc("POST /api/workspaces", func(w http.ResponseWriter, r *http.Request) {
		in, ok := body[struct{ Address, Name string }](w, r)
		if ok {
			reply(w, s.Add(r.Context(), in.Address, in.Name))
		}
	})
	mux.HandleFunc("DELETE /api/adding", func(w http.ResponseWriter, _ *http.Request) {
		s.CancelAdding()
		reply(w, nil)
	})
	mux.HandleFunc("PATCH /api/workspaces/{id}", func(w http.ResponseWriter, r *http.Request) {
		in, ok := body[struct{ Name string }](w, r)
		if ok {
			reply(w, s.Rename(r.PathValue("id"), in.Name))
		}
	})
	mux.HandleFunc("DELETE /api/workspaces/{id}", func(w http.ResponseWriter, r *http.Request) {
		reply(w, s.Remove(r.Context(), r.PathValue("id")))
	})
	mux.HandleFunc("POST /api/workspaces/{id}/login", func(w http.ResponseWriter, r *http.Request) {
		gate, err := s.gateOf(r.PathValue("id"))
		if err == nil {
			err = gate.SignIn()
		}
		reply(w, err)
	})
	mux.HandleFunc("DELETE /api/workspaces/{id}/login", func(w http.ResponseWriter, r *http.Request) {
		gate, err := s.gateOf(r.PathValue("id"))
		if err == nil {
			gate.CancelSignIn()
		}
		reply(w, err)
	})
	mux.HandleFunc("POST /api/active", func(w http.ResponseWriter, r *http.Request) {
		in, ok := body[struct{ ID string }](w, r)
		if ok {
			reply(w, s.Activate(in.ID))
		}
	})
	mux.HandleFunc("POST /api/window", func(w http.ResponseWriter, r *http.Request) {
		in, ok := body[struct{ Action string }](w, r)
		if ok {
			s.o.Native.Window(in.Action)
			reply(w, nil)
		}
	})
	mux.HandleFunc("PUT /api/settings", func(w http.ResponseWriter, r *http.Request) {
		in, ok := body[Settings](w, r)
		if ok {
			reply(w, s.SetSettings(in))
		}
	})
	mux.HandleFunc("POST /api/editor", func(w http.ResponseWriter, _ *http.Request) {
		reply(w, s.PickEditor())
	})
	mux.HandleFunc("POST /api/update", func(w http.ResponseWriter, r *http.Request) {
		found, err := s.CheckUpdate(r.Context())
		if err != nil {
			reply(w, err)
			return
		}
		gateway.WriteJSON(w, http.StatusOK, found)
	})
	mux.HandleFunc("POST /api/update/open", func(w http.ResponseWriter, _ *http.Request) {
		reply(w, s.openUpdate())
	})
	s.computerRoutes(mux)
	files := http.FileServerFS(s.o.Bar)
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Cache-Control", "no-cache")
		h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; font-src 'self' data:; img-src 'self' data:; connect-src 'self'; frame-src http://127.0.0.1:*; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		files.ServeHTTP(w, r)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != s.listener.Addr().String() {
			http.Error(w, "unknown host", http.StatusMisdirectedRequest)
			return
		}
		if r.URL.Path == "/" && s.guard.Enter(w, r) {
			return
		}
		if !s.guard.Allows(r) {
			http.Error(w, "Buka Jentera dari aplikasinya.", http.StatusForbidden)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

// serveEvents sends the state now and after every change, and the orders in between.
func (s *Shell) serveEvents(w http.ResponseWriter, r *http.Request) {
	wake := make(chan struct{}, 1)
	s.mu.Lock()
	s.listeners[wake] = true
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.listeners, wake)
		delete(s.orders, wake)
		s.mu.Unlock()
	}()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	flush := http.NewResponseController(w).Flush
	beat := time.NewTicker(30 * time.Second)
	defer beat.Stop()
	for {
		s.mu.Lock()
		orders := s.orders[wake]
		delete(s.orders, wake)
		s.mu.Unlock()
		if err := send(w, "state", s.State()); err != nil {
			return
		}
		for _, o := range orders {
			if err := send(w, "order", o); err != nil {
				return
			}
		}
		if flush() != nil {
			return
		}
		select {
		case <-wake:
		case <-beat.C:
		case <-r.Context().Done():
			return
		}
	}
}

func send(w io.Writer, kind string, v any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", kind, raw)
	return err
}

func body[T any](w http.ResponseWriter, r *http.Request) (in T, ok bool) {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&in); err != nil {
		gateway.WriteError(w, http.StatusBadRequest, "bad_request", "Isian tidak valid")
		return in, false
	}
	return in, true
}

func reply(w http.ResponseWriter, err error) {
	var taken nameTaken
	if errors.As(err, &taken) {
		gateway.WriteJSON(w, http.StatusConflict, map[string]any{"error": "name_taken", "message": err.Error(), "replaceable": taken.replaceable})
		return
	}
	for known, code := range map[error]string{
		gateway.ErrUnreachable: "unreachable", gateway.ErrNotJentera: "not_jentera", gateway.ErrAppOld: "app_old", gateway.ErrServerOld: "server_old",
	} {
		if errors.Is(err, known) {
			gateway.WriteError(w, http.StatusBadGateway, code, known.Error())
			return
		}
	}
	if err != nil {
		gateway.WriteError(w, http.StatusBadRequest, "failed", Sentence(err))
		return
	}
	gateway.WriteJSON(w, http.StatusOK, map[string]string{"message": "ok"})
}

// Sentence starts with a capital, which Go's errors do not.
func Sentence(err error) string {
	text := err.Error()
	r, n := utf8.DecodeRuneInString(text)
	return string(unicode.ToUpper(r)) + text[n:]
}

// recorder collects an answer that no server sends.
type recorder struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (r *recorder) Header() http.Header         { return r.header }
func (r *recorder) WriteHeader(status int)      { r.status = status }
func (r *recorder) Write(b []byte) (int, error) { return r.body.Write(b) }

func (r *recorder) response(request *http.Request) *http.Response {
	return &http.Response{
		StatusCode: r.status, Status: http.StatusText(r.status), Proto: "HTTP/1.1", ProtoMajor: 1, ProtoMinor: 1,
		Header: r.header, Body: io.NopCloser(&r.body), ContentLength: int64(r.body.Len()), Request: request,
	}
}
