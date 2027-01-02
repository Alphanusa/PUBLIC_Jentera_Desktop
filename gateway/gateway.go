package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"io/fs"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"path"
	"strings"
	"sync"
	"time"
)

// Secrets is where the login is kept: the system's keyring.
type Secrets interface {
	// Get returns ErrNoSecret when there is none.
	Get(name string) (string, error)
	Set(name, value string) error
	Delete(name string) error
}

// ErrNoSecret means that nothing is stored under a name.
var ErrNoSecret = errors.New("no such secret")

// Options say what a gateway serves and whom it tells.
type Options struct {
	ID   string
	Port int
	// Address is the origin of the Jentera server. Transport reaches it.
	Address   string
	Transport http.RoundTripper
	// NoLogin is for the Local workspace, whose Jentera is this app itself.
	NoLogin bool
	Screens fs.FS
	Guard   *Guard
	Secrets Secrets
	// Device is the name that the server shows for this login.
	Device string
	// Shell is the origin of the app's own bar, the only page that may give the screens orders.
	Shell func() string
	Theme func() string
	// SetTheme hears that the user picked another mode in the screens.
	SetTheme func(mode string)
	// OpenBrowser opens an address in the system's browser.
	OpenBrowser func(address string) error
	// Changed hears that State has a new value.
	Changed func()
	// Returned hears that the user came back from the browser.
	Returned func()
	// Asked hears of approvals that wait for the user and that it has not been told of.
	Asked func([]Approval)
	// Wanted hears of requests of AI apps for more access that wait for the user and that it
	// has not been told of. The Local workspace tells of those itself.
	Wanted func([]Access)
	// Noticed hears of everything else that the server tells the user. The Local workspace
	// tells of that itself.
	Noticed func(Notice)
	// Servers hears the present names of servers, by id.
	Servers func(names map[string]string)
	// Editing opens files of servers in an editor on this computer.
	Editing Editing
	Log     *slog.Logger
}

// State is what the app's bar shows about a workspace.
type State struct {
	SignedIn  bool `json:"signed_in"`
	SigningIn bool `json:"signing_in"`
	// LoginError is a code of Jentera's login, or a sentence when the app itself failed.
	LoginError string `json:"login_error"`
	Connected  bool   `json:"connected"`
	// Problem is a sentence for the user about why the workspace can not be used.
	Problem string `json:"problem"`
	Pending int    `json:"pending"`
	// User is who is signed in, as an email address or else a name.
	User string `json:"user"`
	// Editing counts the files of servers that are open in an editor on this computer.
	Editing int `json:"editing"`
}

// Gateway serves one workspace.
type Gateway struct {
	o        Options
	upstream *url.URL
	proxy    *httputil.ReverseProxy
	client   *http.Client
	listener net.Listener
	server   *http.Server
	port     int
	ctx      context.Context
	stop     context.CancelFunc
	edits    *edits

	mu        sync.Mutex
	token     string
	state     State
	login     *errand
	confirm   *errand
	github    *gitHub
	approvals map[string]Approval
	told      map[string]bool
	expiry    *time.Timer
	watching  context.CancelFunc
}

// Start opens the port and, when the user is signed in, follows the workspace's events.
func Start(o Options) (*Gateway, error) {
	upstream, err := url.Parse(o.Address)
	if err != nil {
		return nil, err
	}
	g := &Gateway{
		o: o, upstream: upstream, client: &http.Client{Transport: o.Transport},
		approvals: map[string]Approval{}, told: map[string]bool{},
	}
	// An answer that redirects would take the login along to another address.
	g.client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	g.state.SignedIn = o.NoLogin
	if !o.NoLogin {
		token, err := o.Secrets.Get(g.secret())
		switch {
		case err == nil:
			g.token, g.state.SignedIn = token, true
		case !errors.Is(err, ErrNoSecret):
			o.Log.Error("reading the login failed", "workspace", o.ID, "error", err)
			g.state.Problem = "Login tidak bisa dibaca dari penyimpanan aman di komputer ini."
		}
	}
	if g.listener, g.port, err = Listen(o.Port); err != nil {
		return nil, fmt.Errorf("opening a port: %w", err)
	}
	g.ctx, g.stop = context.WithCancel(context.Background())
	g.edits = &edits{Editing: o.Editing, g: g}
	g.edits.restore()
	g.proxy = &httputil.ReverseProxy{
		Transport:      o.Transport,
		FlushInterval:  -1,
		Rewrite:        g.outgoing,
		ModifyResponse: g.incoming,
		ErrorHandler:   g.unreachable,
		ErrorLog:       slog.NewLogLogger(o.Log.Handler(), slog.LevelDebug),
	}
	g.server = &http.Server{Handler: g, ReadHeaderTimeout: 10 * time.Second, ErrorLog: g.proxy.ErrorLog}
	go func() { _ = g.server.Serve(g.listener) }()
	if g.state.SignedIn {
		g.watch()
	}
	return g, nil
}

// Close stops serving. The login stays in the keyring, and changed copies of files stay
// until they are saved on their server.
func (g *Gateway) Close() {
	g.stop()
	_ = g.server.Close()
	g.edits.close()
}

// ID is the workspace's id.
func (g *Gateway) ID() string { return g.o.ID }

// Port is where it serves, which can differ from the one asked for.
func (g *Gateway) Port() int { return g.port }

// Origin is the address of the screens.
func (g *Gateway) Origin() string { return fmt.Sprintf("http://127.0.0.1:%d", g.port) }

// State returns what the bar shows.
func (g *Gateway) State() State {
	g.mu.Lock()
	defer g.mu.Unlock()
	s := g.state
	s.SigningIn, s.Editing = g.login.open(), len(g.edits.list())
	for _, a := range g.approvals {
		if a.waits() {
			s.Pending++
		}
	}
	return s
}

func (g *Gateway) secret() string { return "login:" + g.o.ID }

func (g *Gateway) currentToken() string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.token
}

const desktopPath = "/_desktop/"

func (g *Gateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// A web page can point its own name to 127.0.0.1, but not change this header.
	if r.Host != g.listener.Addr().String() {
		http.Error(w, "unknown host", http.StatusMisdirectedRequest)
		return
	}
	// The system's browser comes back here, without the cookie of the window.
	if r.URL.Path == "/auth" && r.Method == http.MethodGet {
		g.returned(w, r)
		return
	}
	if r.URL.Path == gitHubStart && r.Method == http.MethodGet {
		g.startGitHub(w, r)
		return
	}
	if !g.o.Guard.Allows(r) {
		if r.URL.Path == gitHubBack && r.Method == http.MethodGet {
			g.returnedGitHub(w, r)
			return
		}
		http.Error(w, "Buka Jentera dari aplikasinya.", http.StatusForbidden)
		return
	}
	switch {
	case r.URL.Path == "/v1/auth/login" && !g.o.NoLogin:
		g.serveLogin(w, r)
	case strings.HasPrefix(r.URL.Path, desktopPath):
		g.serveDesktop(w, r)
	case strings.HasPrefix(r.URL.Path, "/v1/"):
		g.proxy.ServeHTTP(w, r)
	case r.URL.Path == "/theme.js":
		g.serveTheme(w)
	default:
		g.serveScreens(w, r)
	}
}

// serveScreens answers with a file of the web app. Every other address is one of its
// pages, which the same document shows.
func (g *Gateway) serveScreens(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	if info, err := fs.Stat(g.o.Screens, name); err == nil && !info.IsDir() && !strings.HasSuffix(name, ".html") {
		if strings.HasPrefix(name, "_app/immutable/") {
			h.Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			h.Set("Cache-Control", "no-cache")
		}
		http.ServeFileFS(w, r, g.o.Screens, name)
		return
	}
	document, err := fs.ReadFile(g.o.Screens, "200.html")
	if err != nil {
		http.Error(w, "the screens are missing from this build", http.StatusInternalServerError)
		return
	}
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	_, _ = w.Write(bytes.Replace(document, []byte("</head>"), []byte(g.head()), 1))
}

// head tells the screens what only the app knows: where to ask for an editor (see
// edits.serve) and to connect GitHub, and the address of their Jentera for use outside the
// app.
func (g *Gateway) head() string {
	head := `<meta name="jentera-editor" content="` + desktopPath + `edits"><meta name="jentera-github" content="` + desktopPath + `github">`
	if !g.o.NoLogin {
		head += `<meta name="jentera-address" content="` + html.EscapeString(g.o.Address) + `">`
	}
	return head + `<script type="module" src="` + desktopPath + `bridge.js"></script></head>`
}

// Modes of the screens, as their own theme.js stores them.
var modes = map[string]bool{"system": true, "light": true, "dark": true}

// serveTheme replaces the web app's theme.js: the mode belongs to the whole app, while the
// browser engine would keep one for every workspace.
func (g *Gateway) serveTheme(w http.ResponseWriter) {
	mode, _ := json.Marshal(g.o.Theme())
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = fmt.Fprintf(w, `{
	const mode = %s;
	if (mode === 'light' || mode === 'dark') {
		document.documentElement.dataset.theme = mode;
		localStorage.setItem('jentera:mode', mode);
	} else localStorage.removeItem('jentera:mode');
}
`, mode)
}

func (g *Gateway) serveDesktop(w http.ResponseWriter, r *http.Request) {
	if id, ok := strings.CutPrefix(r.URL.Path, desktopPath+"edits"); ok {
		g.edits.serve(w, r, strings.TrimPrefix(id, "/"))
		return
	}
	switch r.Method + " " + strings.TrimPrefix(r.URL.Path, desktopPath) {
	case "GET bridge.js":
		shell, _ := json.Marshal(g.o.Shell())
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = fmt.Fprintf(w, "const shell = %s;\n%s", shell, bridge)
	case "GET wait.js":
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		_, _ = w.Write(waitScript)
	case "POST theme":
		mode, _ := io.ReadAll(io.LimitReader(r.Body, 16))
		if !modes[string(mode)] {
			WriteError(w, http.StatusBadRequest, "bad_request", "Mode itu tidak dikenal")
			return
		}
		g.o.SetTheme(string(mode))
		w.WriteHeader(http.StatusNoContent)
	case "POST open":
		address, _ := io.ReadAll(io.LimitReader(r.Body, 8<<10))
		if err := g.o.OpenBrowser(string(address)); err != nil {
			g.o.Log.Error("opening the browser failed", "error", err)
			WriteError(w, http.StatusBadRequest, "browser_failed", "Browser tidak bisa dibuka")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	case "POST github":
		g.serveGitHub(w, r)
	case "GET confirm":
		g.serveConfirm(w, r)
	case "GET wait":
		g.serveWait(w, r)
	default:
		http.NotFound(w, r)
	}
}

// jsonLimit is the size up to which a JSON body is read for the fields the gateway changes.
const jsonLimit = 256 << 10

func isJSON(h http.Header) bool {
	kind, _, _ := mime.ParseMediaType(h.Get("Content-Type"))
	return kind == "application/json"
}

// outgoing turns a request of the screens into one of an app: with the login, and without
// what belongs to the browser.
func (g *Gateway) outgoing(r *httputil.ProxyRequest) {
	r.SetURL(g.upstream)
	h := r.Out.Header
	for _, name := range []string{"Cookie", "Origin", "Referer", "Authorization"} {
		h.Del(name)
	}
	if token := g.currentToken(); token != "" {
		h.Set("Authorization", "Bearer "+token)
	}
	g.sendReturnHere(r.Out)
}

// sendReturnHere makes a confirmation in the browser come back to this app. The screens ask
// for one of their own paths, which the browser could not open.
func (g *Gateway) sendReturnHere(r *http.Request) {
	if g.o.NoLogin || r.Body == nil || !isJSON(r.Header) || r.ContentLength <= 0 || r.ContentLength > jsonLimit {
		return
	}
	raw, err := io.ReadAll(r.Body)
	r.Body = io.NopCloser(bytes.NewReader(raw))
	var body map[string]json.RawMessage
	var back string
	if err != nil || json.Unmarshal(raw, &body) != nil || json.Unmarshal(body["return_to"], &back) != nil {
		return
	}
	body["return_to"], _ = json.Marshal(g.redirectURI())
	raw, _ = json.Marshal(body)
	r.Body, r.ContentLength = io.NopCloser(bytes.NewReader(raw)), int64(len(raw))
	*r = *r.WithContext(context.WithValue(r.Context(), returnPath{}, back))
}

// returnPath is the context key of the path that the screens asked to come back to.
type returnPath struct{}

// incoming makes an answer safe to show and handles the ones about the login.
func (g *Gateway) incoming(r *http.Response) error {
	h := r.Header
	if r.StatusCode == http.StatusSwitchingProtocols {
		return nil
	}
	for _, name := range []string{"Set-Cookie", "Clear-Site-Data", "Strict-Transport-Security", "Refresh"} {
		h.Del(name)
	}
	// The screens come from this app, never from the server. When a page of the server does
	// open here, it must not act as the screens.
	h.Set("Content-Security-Policy", "sandbox; default-src 'none'")
	h.Set("X-Content-Type-Options", "nosniff")

	request := r.Request
	signedOut := r.StatusCode == http.StatusOK && request.Method == http.MethodPost && request.URL.Path == g.upstream.Path+"/v1/auth/logout"
	back, confirms := request.Context().Value(returnPath{}).(string)
	confirms = confirms && r.StatusCode == http.StatusForbidden
	if g.o.NoLogin || !isJSON(h) || !signedOut && !confirms && r.StatusCode != http.StatusUnauthorized {
		return nil
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, jsonLimit))
	if err != nil {
		return err
	}
	_ = r.Body.Close()
	var answer struct {
		Error string `json:"error"`
		Data  struct {
			ConfirmationURL string `json:"confirmation_url"`
		} `json:"data"`
	}
	_ = json.Unmarshal(raw, &answer)
	switch {
	case signedOut:
		g.signOut(request.Header, "")
		// The browser at that address is not this window.
		raw = replaceData(raw, "logout_url", nil)
	case answer.Error == "unauthenticated":
		g.signOut(request.Header, "")
	case confirms && answer.Error == "confirmation_required":
		g.prepareConfirm(answer.Data.ConfirmationURL, back)
		raw = replaceData(raw, "confirmation_url", g.Origin()+desktopPath+"confirm")
	}
	r.Body, r.ContentLength = io.NopCloser(bytes.NewReader(raw)), int64(len(raw))
	h.Set("Content-Length", fmt.Sprint(len(raw)))
	return nil
}

// replaceData sets one field of the answer's data.
func replaceData(raw []byte, field string, value any) []byte {
	var body, data map[string]json.RawMessage
	if json.Unmarshal(raw, &body) != nil || json.Unmarshal(body["data"], &data) != nil || data == nil {
		return raw
	}
	data[field], _ = json.Marshal(value)
	body["data"], _ = json.Marshal(data)
	changed, err := json.Marshal(body)
	if err != nil {
		return raw
	}
	return changed
}

func (g *Gateway) unreachable(w http.ResponseWriter, r *http.Request, err error) {
	if r.Context().Err() == nil {
		g.o.Log.Warn("request failed", "workspace", g.o.ID, "path", r.URL.Path, "error", err)
	}
	WriteError(w, http.StatusBadGateway, "unreachable", "Jentera di "+g.upstream.Host+" tidak bisa dihubungi. Cek koneksimu, lalu coba lagi.")
}
