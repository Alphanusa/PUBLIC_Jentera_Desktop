package gateway_test

import (
	"encoding/json"
	"errors"
	"html"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/alphanusa/public_jentera_desktop/gateway"
)

// transport answers requests without a network, as the Jentera inside the app does.
type transport func(*http.Request) (*http.Response, error)

func (t transport) RoundTrip(r *http.Request) (*http.Response, error) { return t(r) }

func TestConnectGitHub(t *testing.T) {
	const github = "https://github.com/organizations/contoh/settings/apps/new?state=s1"
	var begun, finished map[string]string
	address, broken := github, false
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/git/github", func(w http.ResponseWriter, r *http.Request) {
		begun = nil
		_ = json.NewDecoder(r.Body).Decode(&begun)
		if begun["organization"] == "salah!" {
			gateway.WriteError(w, 400, "bad_organization", "Nama organisasi salah")
			return
		}
		gateway.WriteJSON(w, 200, map[string]any{"data": map[string]any{"url": address, "manifest": map[string]string{"name": `Jentera "uji"`}}})
	})
	mux.HandleFunc("POST /v1/git/github/finish", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&finished)
		if broken {
			gateway.WriteError(w, 502, "github_unreachable", "GitHub sedang tidak bisa dihubungi")
			return
		}
		gateway.WriteJSON(w, 201, map[string]any{"data": map[string]string{"install_url": "https://github.com/apps/jentera-uji/installations/new"}})
	})
	w := startWith(t, func(o *gateway.Options) {
		o.NoLogin, o.Address, o.Transport = true, "http://lokal", transport(func(r *http.Request) (*http.Response, error) {
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, r)
			return w.Result(), nil
		})
	})
	// The system's browser has none of the app's cookies.
	browser := &http.Client{CheckRedirect: w.window.CheckRedirect}
	visit := func(path string) (*http.Response, string) {
		t.Helper()
		r, err := browser.Get(w.gate.Origin() + path)
		if err != nil {
			t.Fatal(err)
		}
		return r, html.UnescapeString(read(r))
	}

	if r := w.do("POST", "/_desktop/github", `{"organization":"salah!"}`); r.StatusCode != 400 || !strings.Contains(read(r), "Nama organisasi salah") {
		t.Errorf("refusal: %d", r.StatusCode)
	}
	address = "https://jahat.contoh.id/?state=s1"
	if r := w.do("POST", "/_desktop/github", `{}`); r.StatusCode != 502 || len(w.opened) != 0 {
		t.Errorf("another site: %d %v", r.StatusCode, w.opened)
	}
	if r, _ := visit("/koneksi/github?state=&code=c1"); r.StatusCode != 400 {
		t.Errorf("nothing was started: %d", r.StatusCode)
	}

	address = github
	if r := w.do("POST", "/_desktop/github", `{"organization":"contoh"}`); r.StatusCode != 200 {
		t.Fatal(r.StatusCode, read(r))
	}
	if begun["organization"] != "contoh" || begun["back"] != w.gate.Origin() {
		t.Errorf("begun with %v", begun)
	}
	start := strings.TrimPrefix(w.opened[0], w.gate.Origin())
	if r, _ := visit("/github?state=tebakan"); r.StatusCode != 400 {
		t.Errorf("a guess opens the form: %d", r.StatusCode)
	}
	r, page := visit(start)
	if r.StatusCode != 200 || !strings.Contains(page, `action="`+github+`"`) || !strings.Contains(page, `{"name":"Jentera \"uji\""}`) {
		t.Errorf("form: %d %s", r.StatusCode, page)
	}
	if policy := r.Header.Get("Content-Security-Policy"); !strings.Contains(policy, "form-action https://github.com/") || strings.Contains(policy, "script-src 'unsafe") {
		t.Errorf("policy: %s", policy)
	}

	if r, _ := visit("/koneksi/github?state=tebakan&code=c1"); r.StatusCode != 400 || finished != nil {
		t.Errorf("a guess finishes: %d %v", r.StatusCode, finished)
	}
	broken = true
	if r, page := visit("/koneksi/github?state=s1&code=c1"); r.StatusCode != 502 || !strings.Contains(page, "GitHub sedang tidak bisa dihubungi.") {
		t.Errorf("GitHub is away: %d %s", r.StatusCode, page)
	}
	broken = false
	r, _ = visit("/koneksi/github?state=s1&code=c1")
	if r.StatusCode != 303 || r.Header.Get("Location") != "https://github.com/apps/jentera-uji/installations/new" || finished["state"] != "s1" || finished["code"] != "c1" {
		t.Errorf("finish: %d %v %v", r.StatusCode, r.Header, finished)
	}
	if r, _ := visit("/koneksi/github?state=s1&code=c1"); r.StatusCode != 400 {
		t.Errorf("twice: %d", r.StatusCode)
	}
	// In the window the same address is a page of the screens.
	if r := w.do("GET", "/koneksi/github", ""); r.StatusCode != 200 || !strings.Contains(read(r), "layar") {
		t.Errorf("the screens: %d", r.StatusCode)
	}
}

func TestServerKnowsItsOwnAddress(t *testing.T) {
	var sent string
	w := startWith(t, func(o *gateway.Options) {
		o.Transport = transport(func(r *http.Request) (*http.Response, error) {
			if r.URL.Path != "/v1/git/github" {
				return http.DefaultTransport.RoundTrip(r)
			}
			body, _ := io.ReadAll(r.Body)
			sent = r.Header.Get("Authorization")[:12] + string(body)
			w := httptest.NewRecorder()
			gateway.WriteJSON(w, 200, map[string]any{"data": map[string]any{"url": "https://github.com/settings/apps/new?state=s2", "manifest": map[string]string{}}})
			return w.Result(), nil
		})
	})
	w.signIn()
	if r := w.do("POST", "/_desktop/github", `{"organization":""}`); r.StatusCode != 200 || sent != `Bearer token{"organization":""}` {
		t.Error(r.StatusCode, sent)
	}
}

func TestOpenOtherSites(t *testing.T) {
	w := startWith(t, func(o *gateway.Options) {
		open := o.OpenBrowser
		o.OpenBrowser = func(address string) error {
			if !strings.HasPrefix(address, "https://") {
				return errors.New("not a web address")
			}
			return open(address)
		}
	})
	if r := w.do("POST", "/_desktop/open", "https://github.com/apps/x"); r.StatusCode != 204 || len(w.opened) != 1 || w.opened[0] != "https://github.com/apps/x" {
		t.Errorf("%d %v", r.StatusCode, w.opened)
	}
	if r := w.do("POST", "/_desktop/open", "file:///etc/passwd"); r.StatusCode != 400 || len(w.opened) != 1 {
		t.Errorf("%d %v", r.StatusCode, w.opened)
	}
}
