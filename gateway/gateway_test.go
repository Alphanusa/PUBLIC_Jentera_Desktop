package gateway_test

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/coder/websocket"

	"github.com/alphanusa/public_jentera_desktop/gateway"
	"github.com/alphanusa/public_jentera_desktop/internal/fake"
)

var screens = fstest.MapFS{
	"200.html":              {Data: []byte("<html><head><title>x</title></head><body>layar</body></html>")},
	"theme.js":              {Data: []byte("bawaan web")},
	"_app/immutable/app.js": {Data: []byte("kode")},
}

type world struct {
	*testing.T
	jentera *fake.Jentera
	secrets *fake.Secrets
	guard   *gateway.Guard
	gate    *gateway.Gateway
	window  *http.Client

	mu     sync.Mutex
	opened []string
	asked  []string
	wanted []string
	told   []string
	theme  string
	change func(*gateway.Options)
}

func start(t *testing.T) *world { return startWith(t, func(*gateway.Options) {}) }

func startWith(t *testing.T, change func(*gateway.Options)) *world {
	w := &world{T: t, jentera: fake.New(t), secrets: &fake.Secrets{}, guard: gateway.NewGuard(), theme: "dark", change: change}
	w.begin()
	// The window gets its cookie from the bar, on another port of the same address.
	jar, _ := cookiejar.New(nil)
	w.window = &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	l, _, err := gateway.Listen(0)
	if err != nil {
		t.Fatal(err)
	}
	bar := &http.Server{Handler: http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) { w.guard.Enter(rw, r) })}
	go func() { _ = bar.Serve(l) }()
	t.Cleanup(func() { _ = bar.Close() })
	r, err := w.window.Get("http://" + l.Addr().String() + "/?" + w.guard.Query())
	if err != nil || r.StatusCode != http.StatusSeeOther {
		t.Fatal(r, err)
	}
	return w
}

func (w *world) begin() {
	o := gateway.Options{
		ID: "kantor", Address: w.jentera.URL, Transport: http.DefaultTransport, Screens: screens, Guard: w.guard, Secrets: w.secrets, Device: "laptop-dewi",
		Shell: func() string { return "http://127.0.0.1:1" }, Theme: func() string { return w.theme }, SetTheme: func(m string) { w.theme = m },
		OpenBrowser: func(address string) error {
			w.mu.Lock()
			defer w.mu.Unlock()
			w.opened = append(w.opened, address)
			return nil
		},
		Changed: func() {}, Returned: func() {},
		Servers: func(map[string]string) {},
		Asked: func(list []gateway.Approval) {
			w.mu.Lock()
			defer w.mu.Unlock()
			for _, a := range list {
				w.asked = append(w.asked, a.ID+"@"+a.Server.Name)
			}
		},
		Wanted: func(list []gateway.Access) {
			w.mu.Lock()
			defer w.mu.Unlock()
			for _, a := range list {
				w.wanted = append(w.wanted, a.ID+"@"+a.Connection.Name+"@"+a.Server.Name)
			}
		},
		Noticed: func(n gateway.Notice) {
			w.mu.Lock()
			defer w.mu.Unlock()
			w.told = append(w.told, n.Kind+"@"+n.Path)
		},
		Log: slog.New(slog.DiscardHandler),
	}
	w.change(&o)
	var err error
	if w.gate, err = gateway.Start(o); err != nil {
		w.Fatal(err)
	}
	w.Cleanup(w.gate.Close)
}

// browse is the user finishing in the system's browser, which has none of the app's cookies.
func (w *world) browse() string {
	w.mu.Lock()
	address := w.opened[len(w.opened)-1]
	w.mu.Unlock()
	r, err := http.Get(address)
	if err != nil {
		w.Fatal(err)
	}
	return read(r)
}

func (w *world) do(method, path, body string, header ...string) *http.Response {
	r, err := http.NewRequest(method, w.gate.Origin()+path, strings.NewReader(body))
	if err != nil {
		w.Fatal(err)
	}
	if method != http.MethodGet {
		r.Header.Set("Origin", w.gate.Origin())
		r.Header.Set("Content-Type", "application/json")
	}
	for i := 0; i < len(header); i += 2 {
		if r.Header.Set(header[i], header[i+1]); header[i] == "Host" {
			r.Host = header[i+1]
		}
	}
	answer, err := w.window.Do(r)
	if err != nil {
		w.Fatal(err)
	}
	return answer
}

func read(r *http.Response) string {
	defer func() { _ = r.Body.Close() }()
	raw, _ := io.ReadAll(r.Body)
	return string(raw)
}

func (w *world) until(what string, ok func(gateway.State) bool) {
	w.Helper()
	for range 200 {
		if ok(w.gate.State()) {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	w.Fatalf("%s: %+v", what, w.gate.State())
}

func (w *world) signIn() {
	w.Helper()
	if err := w.gate.SignIn(); err != nil {
		w.Fatal(err)
	}
	if page := w.browse(); !strings.Contains(page, "Login berhasil") {
		w.Fatal(page)
	}
	w.until("connected", func(s gateway.State) bool { return s.SignedIn && s.Connected })
}

func TestScreens(t *testing.T) {
	w := start(t)
	for _, path := range []string{"/", "/izin", "/server/1", "/200.html", "/../../etc/passwd"} {
		if body := read(w.do("GET", path, "")); !strings.Contains(body, "layar") || !strings.Contains(body, `/_desktop/bridge.js"></script></head>`) {
			t.Errorf("%s: %s", path, body)
		}
	}
	r := w.do("GET", "/_app/immutable/app.js", "")
	if body := read(r); body != "kode" || !strings.Contains(r.Header.Get("Cache-Control"), "immutable") {
		t.Errorf("file: %q %v", body, r.Header)
	}
	if body := read(w.do("GET", "/theme.js", "")); !strings.Contains(body, `const mode = "dark"`) {
		t.Errorf("theme: %s", body)
	}
	if r := w.do("POST", "/_desktop/theme", "light"); r.StatusCode != http.StatusNoContent || w.theme != "light" {
		t.Errorf("changing the theme: %d, %q", r.StatusCode, w.theme)
	}
}

func TestScreensHearTheirRealAddress(t *testing.T) {
	w := start(t)
	if body := read(w.do("GET", "/", "")); !strings.Contains(body, `<meta name="jentera-address" content="`+w.jentera.URL+`">`) {
		t.Error(body)
	}
	// The Local workspace has none.
	w = startWith(t, func(o *gateway.Options) { o.NoLogin = true })
	if body := read(w.do("GET", "/", "")); strings.Contains(body, "jentera-address") {
		t.Error(body)
	}
}

func TestOnlyTheWindowGetsIn(t *testing.T) {
	w := start(t)
	w.signIn()
	for name, check := range map[string]struct {
		header []string
		method string
		want   int
	}{
		"the window":           {nil, "GET", 200},
		"another host name":    {[]string{"Host", "jahat.contoh.id"}, "GET", 421},
		"no cookie":            {[]string{"Cookie", "x=y"}, "GET", 403},
		"another origin":       {[]string{"Origin", "http://127.0.0.1:1"}, "POST", 403},
		"a post of the window": {nil, "POST", 200},
	} {
		if name == "no cookie" {
			r, err := http.Get(w.gate.Origin() + "/v1/auth/me")
			if err != nil || r.StatusCode != check.want {
				t.Errorf("%s: %v %v", name, r, err)
			}
			continue
		}
		path := map[string]string{"GET": "/v1/auth/me", "POST": "/v1/auth/logout"}[check.method]
		if name == "a post of the window" {
			continue // Ends the login, so it has its own test.
		}
		if r := w.do(check.method, path, "", check.header...); r.StatusCode != check.want {
			t.Errorf("%s: %d, want %d", name, r.StatusCode, check.want)
		}
	}
	// A page of another workspace can open a WebSocket with the cookie, but not hide its origin.
	header := http.Header{"Origin": {"http://127.0.0.1:1"}}
	_, r, err := websocket.Dial(t.Context(), w.gate.Origin()+"/v1/events", &websocket.DialOptions{HTTPClient: w.window, HTTPHeader: header})
	if err == nil || r == nil || r.StatusCode != http.StatusForbidden {
		t.Errorf("WebSocket from another origin: %v %v", r, err)
	}
	header.Set("Origin", w.gate.Origin())
	c, _, err := websocket.Dial(t.Context(), w.gate.Origin()+"/v1/events", &websocket.DialOptions{HTTPClient: w.window, HTTPHeader: header})
	if err != nil {
		t.Fatal(err)
	}
	if _, raw, err := c.Read(t.Context()); err != nil || !strings.Contains(string(raw), "ready") {
		t.Errorf("WebSocket: %s %v", raw, err)
	}
	_ = c.CloseNow()
}

func TestRequestsCarryTheLoginAndNothingElse(t *testing.T) {
	w := start(t)
	w.signIn()
	r := w.do("GET", "/v1/seen?a=1&b=%2F", "", "Referer", w.gate.Origin()+"/sesi/1", "Authorization", "Bearer palsu")
	if body := read(r); r.StatusCode != 200 || !strings.Contains(body, "a=1\\u0026b=%2F") {
		t.Fatalf("%d %s", r.StatusCode, body)
	}
	w.jentera.Do(func() {
		seen := w.jentera.Seen
		if !strings.HasPrefix(seen.Get("Authorization"), "Bearer token-") || seen.Get("Cookie")+seen.Get("Referer")+seen.Get("Origin")+seen.Get("X-Forwarded-For") != "" {
			t.Errorf("the server saw %v", seen)
		}
	})
	if r.Header.Get("Set-Cookie") != "" || !strings.HasPrefix(r.Header.Get("Content-Security-Policy"), "sandbox") {
		t.Errorf("the window got %v", r.Header)
	}
}

func TestSignInFromTheScreens(t *testing.T) {
	w := start(t)
	page := read(w.do("GET", "/v1/auth/login?return_to=%2Fserver%2F1", ""))
	if !strings.Contains(page, "Selesaikan login di browser") || len(w.opened) != 1 || !w.gate.State().SigningIn {
		t.Fatalf("%d opened, %s", len(w.opened), page)
	}
	// A visit with a wrong state, such as from a web page, changes nothing.
	if r, _ := http.Get(w.gate.Origin() + "/auth?code=kode&state=tebakan"); r.StatusCode != 400 || !w.gate.State().SigningIn {
		t.Errorf("a wrong state: %d", r.StatusCode)
	}
	next := make(chan string)
	go func() { next <- read(w.do("GET", "/_desktop/wait?for=login", "")) }()
	w.browse()
	if got := <-next; !strings.Contains(got, `"/server/1"`) {
		t.Errorf("next: %s", got)
	}
	// The same visit again is worth nothing.
	if page := w.browse(); !strings.Contains(page, "tidak berlaku") {
		t.Errorf("a second visit: %s", page)
	}
	// The login outlives the app.
	w.gate.Close()
	w.begin()
	w.until("signed in after a restart", func(s gateway.State) bool { return s.Connected })
}

func TestCancelledSignIn(t *testing.T) {
	w := start(t)
	w.do("GET", "/v1/auth/login?return_to=%2F%2Fjahat.id", "")
	w.gate.CancelSignIn()
	if got := read(w.do("GET", "/_desktop/wait?for=login", "")); !strings.Contains(got, "/masuk?error=login_cancelled") || strings.Contains(got, "jahat") {
		t.Errorf("next: %s", got)
	}
	if page := w.browse(); !strings.Contains(page, "tidak berlaku") || w.gate.State().SignedIn {
		t.Errorf("finishing afterwards: %s", page)
	}
}

func TestSignOut(t *testing.T) {
	w := start(t)
	w.signIn()
	if body := read(w.do("POST", "/v1/auth/logout", "")); !strings.Contains(body, `"logout_url":null`) {
		t.Errorf("answer: %s", body)
	}
	if _, err := w.secrets.Get("login:kantor"); err == nil || w.gate.State().SignedIn {
		t.Errorf("still signed in: %v", err)
	}
	w.signIn()
	w.jentera.EndLogins()
	w.until("ended by the server", func(s gateway.State) bool { return !s.SignedIn })
}

func TestConfirmation(t *testing.T) {
	w := start(t)
	w.signIn()
	r := w.do("POST", "/v1/approvals/1/approve", `{"always":true,"return_to":"/izin?id=1"}`)
	var answer struct {
		Error string
		Data  struct {
			URL string `json:"confirmation_url"`
		}
	}
	if err := json.NewDecoder(r.Body).Decode(&answer); err != nil || r.StatusCode != 403 || answer.Error != "confirmation_required" {
		t.Fatal(r.StatusCode, answer, err)
	}
	path, ok := strings.CutPrefix(answer.Data.URL, w.gate.Origin())
	if !ok {
		t.Fatalf("the screens go to %s", answer.Data.URL)
	}
	read(w.do("GET", path, ""))
	if page := w.browse(); !strings.Contains(page, "Verifikasi berhasil") || w.jentera.Confirmed != 1 {
		t.Errorf("%d confirmed, %s", w.jentera.Confirmed, page)
	}
	if got := read(w.do("GET", "/_desktop/wait?for=confirm", "")); !strings.Contains(got, `"/izin?id=1"`) {
		t.Errorf("next: %s", got)
	}

	read(w.do("POST", "/v1/approvals/1/approve", `{"return_to":"/izin"}`))
	if r, _ := http.Get(w.gate.Origin() + "/auth?confirmation=confirmation_cancelled"); !strings.Contains(read(r), "belum berhasil") {
		t.Error("a cancelled confirmation shows success")
	}
	if got := read(w.do("GET", "/_desktop/wait?for=confirm", "")); !strings.Contains(got, "/izin?confirmation=confirmation_cancelled") {
		t.Errorf("next: %s", got)
	}
}

func TestPendingApprovals(t *testing.T) {
	w := start(t)
	w.jentera.Ask("lama", time.Now().Add(time.Hour))
	w.signIn()
	pending := func(n int) func(gateway.State) bool {
		return func(s gateway.State) bool { return s.Connected && s.Pending == n }
	}
	w.until("one from before", pending(1))
	w.jentera.Ask("baru", time.Now().Add(time.Hour))
	w.until("a new one", pending(2))
	w.jentera.Answer("lama")
	w.until("one answered", pending(1))
	w.jentera.Ask("sebentar", time.Now().Add(700*time.Millisecond))
	w.until("a short one", pending(2))
	w.until("expired by itself", pending(1))
	w.jentera.Drop()
	w.until("the connection broke", func(s gateway.State) bool { return !s.Connected })
	w.until("connected again", pending(1))
	w.mu.Lock()
	defer w.mu.Unlock()
	if got := strings.Join(w.asked, " "); got != "lama@web-1 baru@web-1 sebentar@web-1" {
		t.Errorf("told: %s", got)
	}
}

func TestAccessRequests(t *testing.T) {
	w := start(t)
	w.jentera.Want("lama")
	w.signIn()
	connected := func(s gateway.State) bool { return s.Connected }
	w.until("connected", connected)
	w.jentera.Want("baru")
	w.jentera.Drop()
	w.until("the connection broke", func(s gateway.State) bool { return !s.Connected })
	w.until("connected again", connected)
	w.mu.Lock()
	defer w.mu.Unlock()
	if got := strings.Join(w.wanted, " "); got != "lama@ChatGPT@web-1 baru@ChatGPT@web-1" {
		t.Errorf("told: %s", got)
	}
}

func TestNotices(t *testing.T) {
	w := start(t)
	w.signIn()
	w.until("connected", func(s gateway.State) bool { return s.Connected })
	w.jentera.Notify("agent_done", "/sesi/1")
	w.jentera.Notify("approval", "/izin")
	for _, path := range []string{"javascript:alert(1)", "//jahat.id", `/\jahat.id`, "https://jahat.id"} {
		w.jentera.Notify("agent_failed", path)
	}
	w.jentera.Notify("agent_waiting", "/")
	want := "agent_done@/sesi/1 agent_failed@ agent_failed@ agent_failed@ agent_failed@ agent_waiting@/"
	w.until("the last one", func(gateway.State) bool {
		w.mu.Lock()
		defer w.mu.Unlock()
		return strings.HasSuffix(strings.Join(w.told, " "), "agent_waiting@/")
	})
	if got := strings.Join(w.told, " "); got != want {
		t.Errorf("told: %s", got)
	}
}

func TestProbe(t *testing.T) {
	j := fake.New(t)
	for version, want := range map[string]error{"0.2.0": nil, "0.9.1": nil, "0.1.9": gateway.ErrServerOld, "1.0.0": gateway.ErrAppOld, "x": gateway.ErrNotJentera} {
		j.Do(func() { j.Version = version })
		if _, err := gateway.Probe(t.Context(), http.DefaultTransport, j.URL); err != want {
			t.Errorf("version %s: %v", version, err)
		}
	}
	if _, err := gateway.Probe(t.Context(), http.DefaultTransport, "http://127.0.0.1:1"); err == nil || !strings.HasPrefix(err.Error(), gateway.ErrUnreachable.Error()) {
		t.Errorf("nothing there: %v", err)
	}
}
