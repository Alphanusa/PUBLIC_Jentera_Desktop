package gateway

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// gitHub is a GitHub App that the user is making in the system's browser, where they are
// signed in to GitHub. The browser goes there from a page of this computer, because GitHub
// only takes the description of a new app from a form.
type gitHub struct{ address, manifest, state string }

const (
	gitHubStart = "/github"
	// gitHubBack is where GitHub returns the browser to with a code. A server has the same
	// page at its own address, so only the Local workspace sees it here.
	gitHubBack = "/koneksi/github"
	gitHubWeb  = "https://github.com/"
)

// serveGitHub opens the browser to connect GitHub, for the screens.
func (g *Gateway) serveGitHub(w http.ResponseWriter, r *http.Request) {
	var asked struct{ Organization string }
	if json.NewDecoder(io.LimitReader(r.Body, 4<<10)).Decode(&asked) != nil {
		WriteError(w, http.StatusBadRequest, "bad_request", "Isian tidak valid")
		return
	}
	in := map[string]string{"organization": asked.Organization}
	if g.o.NoLogin {
		in["back"] = g.Origin()
	}
	var form struct {
		URL      string          `json:"url"`
		Manifest json.RawMessage `json:"manifest"`
	}
	if err := g.call(r.Context(), http.MethodPost, "/v1/git/github", in, &form); err != nil {
		var refused *Refusal
		if errors.As(err, &refused) {
			WriteError(w, refused.Status, refused.Code, refused.Message)
			return
		}
		WriteError(w, http.StatusBadGateway, "unreachable", ErrUnreachable.Error())
		return
	}
	to, err := url.Parse(form.URL)
	if err != nil || !strings.HasPrefix(form.URL, gitHubWeb) || to.Query().Get("state") == "" {
		WriteError(w, http.StatusBadGateway, "bad_address", "Jentera memberi alamat yang bukan GitHub")
		return
	}
	one := &gitHub{address: form.URL, manifest: string(form.Manifest), state: to.Query().Get("state")}
	g.mu.Lock()
	g.github = one
	g.mu.Unlock()
	if err := g.o.OpenBrowser(g.Origin() + gitHubStart + "?" + url.Values{"state": {one.state}}.Encode()); err != nil {
		g.o.Log.Error("opening the browser failed", "error", err)
		WriteError(w, http.StatusInternalServerError, "browser_failed", "Browser tidak bisa dibuka")
		return
	}
	WriteJSON(w, http.StatusOK, struct{}{})
}

// connecting returns the app that is being made, when the browser knows its state. Anyone on
// this computer can open these pages, but only the browser that was sent here has that.
func (g *Gateway) connecting(w http.ResponseWriter, r *http.Request) *gitHub {
	g.mu.Lock()
	one := g.github
	g.mu.Unlock()
	if one == nil || subtle.ConstantTimeCompare([]byte(r.URL.Query().Get("state")), []byte(one.state)) != 1 {
		show(w, http.StatusBadRequest, pageData{Title: "Halaman ini sudah tidak berlaku", Text: "Kembali ke aplikasi Jentera, lalu tekan Hubungkan GitHub lagi."})
		return nil
	}
	return one
}

// startGitHub shows the form that takes the browser to GitHub.
func (g *Gateway) startGitHub(w http.ResponseWriter, r *http.Request) {
	if one := g.connecting(w, r); one != nil {
		show(w, http.StatusOK, pageData{Title: "Membuka GitHub", Text: "Di sana tekan Create GitHub App, pilih repo, lalu tekan Install.", Address: one.address, Manifest: one.manifest, Nonce: random()})
	}
}

// returnedGitHub stores the app that was made, and goes on to where its repos are picked.
func (g *Gateway) returnedGitHub(w http.ResponseWriter, r *http.Request) {
	one := g.connecting(w, r)
	if one == nil {
		return
	}
	var app struct {
		InstallURL string `json:"install_url"`
	}
	if err := g.call(r.Context(), http.MethodPost, "/v1/git/github/finish", map[string]string{"state": one.state, "code": r.URL.Query().Get("code")}, &app); err != nil {
		text := "Muat ulang halaman ini untuk mencoba lagi."
		var refused *Refusal
		if errors.As(err, &refused) {
			text = refused.Message + "."
		}
		show(w, http.StatusBadGateway, pageData{Title: "GitHub belum terhubung", Text: text})
		return
	}
	g.mu.Lock()
	if g.github == one {
		g.github = nil
	}
	g.mu.Unlock()
	if !strings.HasPrefix(app.InstallURL, gitHubWeb) {
		show(w, http.StatusOK, pageData{Title: "GitHub terhubung", Text: "Kembali ke aplikasi Jentera untuk memilih repo."})
		return
	}
	w.Header().Set("Referrer-Policy", "no-referrer")
	http.Redirect(w, r, app.InstallURL, http.StatusSeeOther)
}
