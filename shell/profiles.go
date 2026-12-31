package shell

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/alphanusa/public_jentera_agent/windows/agent"

	"github.com/alphanusa/public_jentera_desktop/gateway"
)

// Place is where Codex or Claude Code keeps a login: in the folder of a profile, or with ""
// where it does so by itself.
type Place struct{ Provider, Folder string }

// Login is what a program says about its login in a place.
type Login struct {
	Installed bool   `json:"installed"` // the program
	Status    string `json:"status"`    // logged_in, logged_out, cli_missing, or unknown
	Email     string `json:"email"`
	Plan      string `json:"plan"`
	Method    string `json:"method"`
}

// Logins runs the AI programs of this computer to look after their logins. Neither it nor
// this app sees a password or a token.
type Logins interface {
	Look(ctx context.Context, places []Place) (map[Place]Login, error)
	// Login waits until the user finished the login in a browser. It calls show with the
	// link for that, and code gets what the page of Claude Code gives when the browser can
	// not reach it.
	Login(ctx context.Context, at Place, code <-chan string, show func(link string)) error
	Logout(ctx context.Context, at Place) error
}

// ComputerProfile is a login of Codex or Claude Code on this computer.
type ComputerProfile struct {
	ID       string `json:"id"`
	Provider string `json:"provider"`
	Name     string `json:"name"`
	// Own is the login that was here without Jentera, which never changes it.
	Own      bool   `json:"own"`
	Note     string `json:"note"`
	AskFirst bool   `json:"ask_first"`
	// Workspaces may use it.
	Workspaces []string `json:"workspaces"`
	// Login is null before the program was asked.
	Login *Login `json:"login"`
}

// SigningIn is the login that waits for the user, or that failed.
type SigningIn struct {
	Profile string `json:"profile"`
	// Link is empty until the program gave it.
	Link  string `json:"link"`
	Error string `json:"error"`
}

const (
	lookTime    = time.Minute
	signingTime = 15 * time.Minute
)

var (
	errProfile   = errors.New("Profil itu tidak ada")
	errNoSigning = errors.New("Login itu sudah berakhir. Mulai lagi")
	errSignTime  = errors.New("Waktunya habis. Mulai lagi")
	errCode      = errors.New("Kode itu tidak lengkap")
	errNoLogins  = errors.New("Login Codex dan Claude Code tidak bisa diperiksa di sini")
)

func place(p agent.Profile) Place {
	if p.Own {
		return Place{Provider: p.Provider}
	}
	return Place{Provider: p.Provider, Folder: p.ID}
}

// profiles is the list for the state. owner has the workspace of every link.
func (s *Shell) profiles(owner map[string]string) []ComputerProfile {
	list := []ComputerProfile{}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, p := range s.o.Agent.Profiles() {
		view := ComputerProfile{ID: p.ID, Provider: p.Provider, Name: p.Name, Own: p.Own, Note: p.Note, AskFirst: p.AskFirst, Workspaces: []string{}}
		for _, id := range p.Links {
			if at := owner[id]; at != "" {
				view.Workspaces = append(view.Workspaces, at)
			}
		}
		if login, ok := s.logins[place(p)]; ok {
			view.Login = &login
		}
		list = append(list, view)
	}
	return list
}

func (s *Shell) profile(id string) (agent.Profile, error) {
	list := s.o.Agent.Profiles()
	if at := slices.IndexFunc(list, func(p agent.Profile) bool { return p.ID == id }); at >= 0 {
		return list[at], nil
	}
	return agent.Profile{}, errProfile
}

// CheckLogins asks the programs again who is signed in, and tells the workspaces when that
// is somebody else.
func (s *Shell) CheckLogins(ctx context.Context) error {
	if s.o.Logins == nil {
		return errNoLogins
	}
	s.mu.Lock()
	if s.checking {
		s.mu.Unlock()
		return nil
	}
	s.checking = true
	s.mu.Unlock()
	s.tell()
	ctx, cancel := context.WithTimeout(ctx, lookTime)
	defer cancel()
	var places []Place
	for _, p := range s.o.Agent.Profiles() {
		places = append(places, place(p))
	}
	found, err := s.o.Logins.Look(ctx, places)
	s.mu.Lock()
	s.checking = false
	changed := false
	if err == nil {
		for at, login := range found {
			before, known := s.logins[at]
			changed = changed || known && before != login
		}
		s.logins = found
	}
	s.mu.Unlock()
	s.tell()
	if changed {
		s.o.Agent.LoginChanged()
	}
	if err != nil {
		s.o.Log.Error("looking at the logins of AI programs failed", "error", err)
		return errNoLogins
	}
	return nil
}

// SignIn starts the login of a profile in the browser. Only one can go on at a time.
func (s *Shell) SignIn(id string) error {
	p, err := s.profile(id)
	switch {
	case err != nil:
		return err
	case p.Own:
		return agent.ErrProfileOwn
	case s.o.AgentProblem != "":
		return errors.New(s.o.AgentProblem) // its files would belong to the administrator
	case s.o.Logins == nil:
		return errNoLogins
	}
	s.CancelSignIn()
	ctx, cancel := context.WithTimeoutCause(context.Background(), signingTime, errSignTime)
	now := &signing{SigningIn: SigningIn{Profile: id}, cancel: cancel, code: make(chan string, 1)}
	s.mu.Lock()
	s.signing = now
	s.mu.Unlock()
	s.tell()
	go func() {
		defer cancel()
		err := s.o.Logins.Login(ctx, place(p), now.code, func(link string) {
			s.mu.Lock()
			now.Link = link
			s.mu.Unlock()
			s.tell()
			// Claude Code opens the browser by itself, with a link that needs no code.
			if p.Provider == agent.ProviderCodex {
				if err := s.openBrowser(link); err != nil {
					s.o.Log.Warn("opening the browser failed", "error", err)
				}
			}
		})
		if errors.Is(ctx.Err(), context.Canceled) {
			return
		}
		if ctx.Err() != nil {
			err = context.Cause(ctx)
		}
		s.mu.Lock()
		if err != nil {
			now.Error = Sentence(err)
		} else if s.signing == now {
			s.signing = nil
		}
		s.mu.Unlock()
		s.tell()
		if err != nil {
			s.o.Log.Warn("a login of an AI program failed", "provider", p.Provider, "error", err)
			return
		}
		s.o.Native.ShowWindow()
		if err := s.CheckLogins(context.Background()); err == nil {
			s.o.Agent.LoginChanged()
		}
	}()
	return nil
}

// signing is a login that goes on. Shell.mu guards what the bar shows of it.
type signing struct {
	SigningIn
	cancel context.CancelFunc
	code   chan string
}

// CancelSignIn stops the login that waits for the user.
func (s *Shell) CancelSignIn() {
	s.mu.Lock()
	now := s.signing
	s.signing = nil
	s.mu.Unlock()
	if now != nil {
		now.cancel()
		s.tell()
	}
}

// current is the login that waits for the user and can go on.
func (s *Shell) current() (signing, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.signing == nil || s.signing.Error != "" || s.signing.Link == "" {
		return signing{}, errNoSigning
	}
	return *s.signing, nil
}

// sendCode gives Claude Code what the user copied from its page. It is not kept.
func (s *Shell) sendCode(code string) error {
	code = strings.TrimSpace(code)
	if code == "" || strings.ContainsFunc(code, unicode.IsControl) {
		return errCode
	}
	now, err := s.current()
	if err != nil {
		return err
	}
	select {
	case now.code <- code + "\n":
	default: // The program did not take the one before.
	}
	return nil
}

// profileInput is what the bar sends about a profile. Workspaces may use it, and nil
// leaves that as it is.
type profileInput struct {
	Provider, Name, Note string
	AskFirst             bool `json:"ask_first"`
	Workspaces           []string
}

// SaveProfile adds a profile, or changes the one with this id.
func (s *Shell) SaveProfile(id string, in profileInput) (string, error) {
	p, err := s.o.Agent.SaveProfile(agent.Profile{ID: id, Provider: in.Provider, Name: in.Name, Note: in.Note, AskFirst: in.AskFirst})
	if err != nil || in.Workspaces == nil {
		return p.ID, err
	}
	// Only links that the bar shows, so one of a workspace that it does not know stays.
	for _, w := range s.o.Store.List() {
		link, ok := s.link(w)
		if on := slices.Contains(in.Workspaces, w.ID); ok && on != slices.Contains(p.Links, link.ID) {
			err = errors.Join(err, s.o.Agent.AllowProfile(p.ID, link.ID, on))
		}
	}
	return p.ID, err
}

// RemoveProfile signs a profile out and removes it.
func (s *Shell) RemoveProfile(ctx context.Context, id string) error {
	p, err := s.profile(id)
	if err != nil {
		return err
	}
	if p.Own {
		return agent.ErrProfileOwn
	}
	s.mu.Lock()
	mine := s.signing != nil && s.signing.Profile == id
	s.mu.Unlock()
	if mine {
		s.CancelSignIn()
	}
	if s.o.Logins != nil {
		// Its files go anyway, but the program may keep something elsewhere.
		ctx, cancel := context.WithTimeout(ctx, lookTime)
		defer cancel()
		if err := s.o.Logins.Logout(ctx, place(p)); err != nil {
			s.o.Log.Warn("signing out a profile failed", "provider", p.Provider, "error", err)
		}
	}
	if err := s.o.Agent.RemoveProfile(id); err != nil {
		s.o.Log.Error("removing a profile failed", "error", err)
		return errors.New("File login-nya tidak bisa dihapus. Hentikan sesi yang memakai profil ini, lalu coba lagi")
	}
	return nil
}

func (s *Shell) profileRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/computer/profiles", func(w http.ResponseWriter, r *http.Request) {
		in, ok := body[profileInput](w, r)
		if !ok {
			return
		}
		id, err := s.SaveProfile("", in)
		if err != nil {
			reply(w, err)
			return
		}
		gateway.WriteJSON(w, http.StatusOK, map[string]string{"id": id})
	})
	mux.HandleFunc("PUT /api/computer/profiles", func(w http.ResponseWriter, r *http.Request) {
		if in, ok := body[struct{ Order []string }](w, r); ok {
			reply(w, s.o.Agent.OrderProfiles(in.Order))
		}
	})
	mux.HandleFunc("PATCH /api/computer/profiles/{id}", func(w http.ResponseWriter, r *http.Request) {
		if in, ok := body[profileInput](w, r); ok {
			_, err := s.SaveProfile(r.PathValue("id"), in)
			reply(w, err)
		}
	})
	mux.HandleFunc("DELETE /api/computer/profiles/{id}", func(w http.ResponseWriter, r *http.Request) {
		reply(w, s.RemoveProfile(r.Context(), r.PathValue("id")))
	})
	mux.HandleFunc("POST /api/computer/profiles/{id}/login", func(w http.ResponseWriter, r *http.Request) {
		reply(w, s.SignIn(r.PathValue("id")))
	})
	mux.HandleFunc("POST /api/computer/logins", func(w http.ResponseWriter, r *http.Request) {
		reply(w, s.CheckLogins(context.WithoutCancel(r.Context())))
	})
	mux.HandleFunc("DELETE /api/computer/login", func(w http.ResponseWriter, _ *http.Request) {
		s.CancelSignIn()
		reply(w, nil)
	})
	mux.HandleFunc("POST /api/computer/login/open", func(w http.ResponseWriter, _ *http.Request) {
		now, err := s.current()
		if err == nil {
			err = s.openBrowser(now.Link)
		}
		reply(w, err)
	})
	mux.HandleFunc("POST /api/computer/login/code", func(w http.ResponseWriter, r *http.Request) {
		in, ok := body[struct{ Code string }](w, r)
		if !ok {
			return
		}
		reply(w, s.sendCode(in.Code))
	})
}
