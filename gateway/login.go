package gateway

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

var (
	//go:embed bridge.js
	bridge []byte
	//go:embed wait.js
	waitScript []byte
	//go:embed page.html
	pageSource string
	page       = template.Must(template.New("page").Parse(pageSource))
)

// errand is something that the user finishes in the system's browser.
type errand struct {
	state    string
	verifier string
	address  string
	// back is the page of the screens to show afterwards.
	back string
	done chan struct{}
	// failure is set before done closes: a code of Jentera, or a sentence.
	failure string
}

func (e *errand) open() bool {
	if e == nil {
		return false
	}
	select {
	case <-e.done:
		return false
	default:
		return true
	}
}

// finish ends the errand once, with g.mu held.
func (e *errand) finish(failure string) {
	if e.open() {
		e.failure = failure
		close(e.done)
	}
}

func (g *Gateway) redirectURI() string { return g.Origin() + "/auth" }

// SignIn opens the login page in the system's browser. The answer arrives at /auth.
func (g *Gateway) SignIn() error { return g.signIn("/") }

func (g *Gateway) signIn(back string) error {
	e := &errand{state: random(), verifier: random(), back: back, done: make(chan struct{})}
	challenge := sha256.Sum256([]byte(e.verifier))
	e.address = g.upstream.JoinPath("/v1/auth/app/login").String() + "?" + url.Values{
		"redirect_uri":   {g.redirectURI()},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(challenge[:])},
		"state":          {e.state},
		"name":           {g.o.Device},
	}.Encode()
	g.mu.Lock()
	if g.login.open() {
		// The page that waits for the previous attempt keeps waiting for this one.
		e.done, e.back = g.login.done, g.login.back
	}
	g.login = e
	g.state.LoginError = ""
	g.mu.Unlock()
	g.o.Changed()
	if err := g.o.OpenBrowser(e.address); err != nil {
		g.o.Log.Error("opening the browser failed", "error", err)
		g.endSignIn(e, "Browser tidak bisa dibuka.")
		return errors.New("Browser tidak bisa dibuka")
	}
	return nil
}

// CancelSignIn stops waiting for the browser.
func (g *Gateway) CancelSignIn() {
	g.mu.Lock()
	e := g.login
	g.mu.Unlock()
	if e.open() {
		g.endSignIn(e, "login_cancelled")
	}
}

func (g *Gateway) endSignIn(e *errand, failure string) {
	g.mu.Lock()
	if g.login == e {
		g.state.LoginError = failure
	}
	e.finish(failure)
	g.mu.Unlock()
	g.o.Changed()
}

// returned handles the browser's visit to /auth. Anyone can open that address, so nothing
// happens without a value that only the expected visit has.
func (g *Gateway) returned(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if code, failure := q.Get("confirmation_code"), q.Get("confirmation"); code != "" || failure != "" {
		g.confirmed(w, r, code, failure)
		return
	}
	g.mu.Lock()
	e := g.login
	g.mu.Unlock()
	if !e.open() || subtle.ConstantTimeCompare([]byte(q.Get("state")), []byte(e.state)) != 1 {
		show(w, http.StatusBadRequest, pageData{Title: "Login ini sudah tidak berlaku", Text: "Kembali ke aplikasi Jentera, lalu login lagi dari sana."})
		return
	}
	failure := q.Get("error")
	if failure == "" {
		failure = g.exchange(r.Context(), e, q.Get("code"))
	}
	g.endSignIn(e, failure)
	g.o.Returned()
	if failure != "" {
		show(w, http.StatusOK, pageData{Title: "Login belum berhasil", Text: "Kembali ke aplikasi Jentera untuk melihat sebabnya dan mencoba lagi."})
		return
	}
	show(w, http.StatusOK, pageData{Title: "Login berhasil", Text: "Kembali ke aplikasi Jentera. Halaman ini boleh ditutup."})
}

// exchange turns the code into a login and stores it. It returns why it failed.
func (g *Gateway) exchange(ctx context.Context, e *errand, code string) string {
	var answer struct {
		Token string `json:"token"`
	}
	if err := g.call(ctx, http.MethodPost, "/v1/auth/app/token", map[string]string{"code": code, "code_verifier": e.verifier}, &answer); err != nil {
		var refused *Refusal
		if errors.As(err, &refused) {
			if refused.Code == "invalid_code" {
				return "login_expired"
			}
			return refused.Message
		}
		g.o.Log.Error("exchanging the login code failed", "workspace", g.o.ID, "error", err)
		return "Jentera tidak bisa dihubungi setelah login. Coba lagi."
	}
	if answer.Token == "" {
		return "Jentera tidak memberikan login. Coba lagi."
	}
	if err := g.o.Secrets.Set(g.secret(), answer.Token); err != nil {
		g.o.Log.Error("storing the login failed", "workspace", g.o.ID, "error", err)
		return "Login tidak bisa disimpan di penyimpanan aman komputer ini."
	}
	g.mu.Lock()
	g.token = answer.Token
	g.state.SignedIn, g.state.Problem = true, ""
	g.mu.Unlock()
	g.watch()
	return ""
}

// SignOut ends the login at the server too, when it can be reached.
func (g *Gateway) SignOut(ctx context.Context) {
	token := g.currentToken()
	if token == "" {
		return
	}
	if err := g.call(ctx, http.MethodPost, "/v1/auth/logout", nil, nil); err != nil {
		g.o.Log.Warn("ending the login at the server failed", "workspace", g.o.ID, "error", err)
	}
	g.signOut(http.Header{"Authorization": {"Bearer " + token}}, "")
}

// signOut forgets the login that a request was made with. A newer one stays.
func (g *Gateway) signOut(used http.Header, problem string) {
	g.mu.Lock()
	if g.token == "" || used.Get("Authorization") != "Bearer "+g.token {
		g.mu.Unlock()
		return
	}
	g.token = ""
	g.state.SignedIn, g.state.Connected, g.state.Problem = false, false, problem
	clear(g.approvals)
	if g.watching != nil {
		g.watching()
	}
	g.mu.Unlock()
	if err := g.o.Secrets.Delete(g.secret()); err != nil && !errors.Is(err, ErrNoSecret) {
		g.o.Log.Error("deleting the login failed", "workspace", g.o.ID, "error", err)
	}
	g.o.Changed()
}

// serveLogin is where the screens go to sign in. They come back when the browser is done.
func (g *Gateway) serveLogin(w http.ResponseWriter, r *http.Request) {
	g.mu.Lock()
	waiting := g.login.open()
	g.mu.Unlock()
	if !waiting {
		if err := g.signIn(ownPath(r.URL.Query().Get("return_to"))); err != nil {
			http.Redirect(w, r, "/masuk?error=browser", http.StatusSeeOther)
			return
		}
	}
	show(w, http.StatusOK, pageData{Title: "Selesaikan login di browser", Text: "Setelah login, kembali ke sini.", Wait: "login"})
}

// prepareConfirm remembers where the user confirms a request again.
func (g *Gateway) prepareConfirm(address, back string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.confirm.finishIfOpen("confirmation_expired")
	g.confirm = &errand{address: address, back: ownPath(back), done: make(chan struct{})}
}

func (e *errand) finishIfOpen(failure string) {
	if e != nil {
		e.finish(failure)
	}
}

func (g *Gateway) serveConfirm(w http.ResponseWriter, r *http.Request) {
	g.mu.Lock()
	e := g.confirm
	g.mu.Unlock()
	if !e.open() {
		http.Redirect(w, r, "/izin", http.StatusSeeOther)
		return
	}
	if err := g.o.OpenBrowser(e.address); err != nil {
		g.o.Log.Error("opening the browser failed", "error", err)
		http.Redirect(w, r, withResult(e.back, "confirmation_failed"), http.StatusSeeOther)
		return
	}
	show(w, http.StatusOK, pageData{Title: "Verifikasi di browser", Text: "Selesaikan verifikasi di browser, lalu kembali ke sini.", Wait: "confirm", Again: desktopPath + "confirm", Back: e.back})
}

func (g *Gateway) confirmed(w http.ResponseWriter, r *http.Request, code, failure string) {
	g.mu.Lock()
	e := g.confirm
	g.mu.Unlock()
	if !e.open() {
		show(w, http.StatusBadRequest, pageData{Title: "Verifikasi ini sudah tidak berlaku", Text: "Kembali ke aplikasi Jentera, lalu coba lagi dari sana."})
		return
	}
	if code != "" {
		// The code only works for the login that started it, so nobody else's can approve here.
		if err := g.call(r.Context(), http.MethodPost, "/v1/auth/app/confirm", map[string]string{"confirmation_code": code}, nil); err != nil {
			failure = "confirmation_failed"
			var refused *Refusal
			if errors.As(err, &refused) && refused.Code != "invalid_code" {
				failure = refused.Code
			}
		}
	}
	g.mu.Lock()
	e.finish(failure)
	g.mu.Unlock()
	g.o.Returned()
	if failure != "" {
		show(w, http.StatusOK, pageData{Title: "Verifikasi belum berhasil", Text: "Kembali ke aplikasi Jentera untuk melihat sebabnya dan mencoba lagi."})
		return
	}
	show(w, http.StatusOK, pageData{Title: "Verifikasi berhasil", Text: "Kembali ke aplikasi Jentera. Halaman ini boleh ditutup."})
}

// serveWait answers when the errand is done, with the page to show next.
func (g *Gateway) serveWait(w http.ResponseWriter, r *http.Request) {
	g.mu.Lock()
	e := g.login
	if r.URL.Query().Get("for") == "confirm" {
		e = g.confirm
	}
	g.mu.Unlock()
	if e == nil {
		WriteJSON(w, http.StatusOK, map[string]string{"next": "/"})
		return
	}
	select {
	case <-e.done:
	case <-time.After(25 * time.Second):
		WriteJSON(w, http.StatusOK, map[string]string{})
		return
	case <-r.Context().Done():
		return
	case <-g.ctx.Done():
		return
	}
	g.mu.Lock()
	next := e.back
	switch {
	case e == g.confirm:
		next = withResult(e.back, e.failure)
	case !g.state.SignedIn:
		next = "/masuk?" + url.Values{"error": {errorCode(g.state.LoginError)}, "return_to": {e.back}}.Encode()
	}
	g.mu.Unlock()
	WriteJSON(w, http.StatusOK, map[string]string{"next": next})
}

var codePattern = regexp.MustCompile(`^[a-z_]+$`)

// errorCode is what the web app's login page can show; the bar shows the whole sentence.
func errorCode(failure string) string {
	if codePattern.MatchString(failure) {
		return failure
	}
	return "login_failed"
}

func withResult(back, failure string) string {
	if failure == "" {
		return back
	}
	separator := "?"
	if strings.Contains(back, "?") {
		separator = "&"
	}
	return back + separator + url.Values{"confirmation": {failure}}.Encode()
}

// ownPath keeps only paths of this origin, so an answer can not lead somewhere else.
func ownPath(p string) string {
	if len(p) > 0 && p[0] == '/' && (len(p) == 1 || p[1] != '/' && p[1] != '\\') {
		return p
	}
	return "/"
}

type pageData struct {
	Title, Text string
	// Wait is the errand to wait for; without it the page is for the system's browser.
	Wait, Again, Back string
	// Address receives Manifest from a form that sends itself, with the script that has Nonce.
	Address, Manifest, Nonce string
}

func show(w http.ResponseWriter, status int, data pageData) {
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	if data.Address == "" {
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; connect-src 'self'; style-src 'unsafe-inline'")
	} else {
		// Without an origin, the other side could take the form for a forged one.
		h.Set("Referrer-Policy", "strict-origin")
		h.Set("Content-Security-Policy", "default-src 'none'; script-src 'nonce-"+data.Nonce+"'; style-src 'unsafe-inline'; form-action "+gitHubWeb)
	}
	w.WriteHeader(status)
	_ = page.Execute(w, data)
}

// Refusal is an answer of Jentera that is not a success.
type Refusal struct {
	Status        int
	Code, Message string
}

func (r *Refusal) Error() string { return fmt.Sprintf("%d %s: %s", r.Status, r.Code, r.Message) }

// Client sends requests to the workspace's server with the user's login. Use it at once:
// after signing out, its requests are refused.
func (g *Gateway) Client() *http.Client {
	return &http.Client{Transport: bearer{g, g.currentToken()}, CheckRedirect: g.client.CheckRedirect}
}

type bearer struct {
	g     *Gateway
	token string
}

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Scheme != b.g.upstream.Scheme || r.URL.Host != b.g.upstream.Host {
		return nil, errors.New("the login is not for this address")
	}
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+b.token)
	return b.g.o.Transport.RoundTrip(r)
}

// Call makes one of the app's own requests, and reads the answer's data into out. An
// answer that is not a success is a *Refusal.
func (g *Gateway) Call(ctx context.Context, method, path string, in, out any) error {
	return g.call(ctx, method, path, in, out)
}

// call makes one of the app's own requests, and reads the answer's data into out.
func (g *Gateway) call(ctx context.Context, method, path string, in, out any) error {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	var body io.Reader
	if in != nil {
		raw, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(raw)
	}
	address := *g.upstream
	target, err := address.Parse(path)
	if err != nil {
		return err
	}
	r, err := http.NewRequestWithContext(ctx, method, target.String(), body)
	if err != nil {
		return err
	}
	if in != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	if token := g.currentToken(); token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	return Do(g.client, r, out)
}

// Do sends r and reads the data of Jentera's answer into out, when that is not nil.
func Do(client *http.Client, r *http.Request, out any) error {
	answer, err := client.Do(r)
	if err != nil {
		return err
	}
	defer func() { _ = answer.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(answer.Body, 32<<20))
	if err != nil {
		return err
	}
	if answer.StatusCode != http.StatusOK && answer.StatusCode != http.StatusCreated {
		return refusal(answer.StatusCode, raw)
	}
	var parsed struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return fmt.Errorf("reading the answer: %w", err)
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(parsed.Data, out)
}

// refusal reads an answer that is not a success.
func refusal(status int, raw []byte) *Refusal {
	var parsed struct{ Error, Message string }
	_ = json.Unmarshal(raw, &parsed)
	return &Refusal{Status: status, Code: parsed.Error, Message: parsed.Message}
}
