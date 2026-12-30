// Package fake is a pretend Jentera server for tests. It keeps to the parts of the
// contract that the desktop app itself uses, and checks what the app sends.
package fake

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// Jentera is the server and what it has seen.
type Jentera struct {
	*httptest.Server
	t testing.TB

	mu        sync.Mutex
	Version   string
	challenge string
	back      string
	state     string
	tokens    map[string]bool
	approvals []map[string]any
	sockets   map[*websocket.Conn]bool
	// Confirmed counts the confirmations that arrived with the right code.
	Confirmed int
	// Seen are the headers of the last request to /v1/seen.
	Seen http.Header
}

// New starts a server that stops with the test.
func New(t testing.TB) *Jentera {
	j := &Jentera{t: t, Version: "0.2.0", tokens: map[string]bool{}, sockets: map[*websocket.Conn]bool{}}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/info", func(w http.ResponseWriter, _ *http.Request) {
		j.mu.Lock()
		defer j.mu.Unlock()
		data(w, map[string]string{"name": "Jentera Uji", "api_version": j.Version, "apps_url": ""})
	})
	mux.HandleFunc("GET /v1/auth/app/login", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		j.mu.Lock()
		j.challenge, j.back, j.state = q.Get("code_challenge"), q.Get("redirect_uri"), q.Get("state")
		j.mu.Unlock()
		http.Redirect(w, r, j.back+"?"+url.Values{"code": {"kode"}, "state": {q.Get("state")}}.Encode(), http.StatusFound)
	})
	mux.HandleFunc("POST /v1/auth/app/token", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Code     string `json:"code"`
			Verifier string `json:"code_verifier"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		sum := sha256.Sum256([]byte(in.Verifier))
		j.mu.Lock()
		defer j.mu.Unlock()
		if in.Code != "kode" || j.challenge == "" || base64.RawURLEncoding.EncodeToString(sum[:]) != j.challenge {
			fail(w, 400, "invalid_code", nil)
			return
		}
		j.challenge = ""
		token := "token-" + in.Verifier[:8]
		j.tokens[token] = true
		data(w, map[string]any{"token": token, "expires_at": time.Now().Add(time.Hour)})
	})
	signedIn := func(h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			j.mu.Lock()
			ok := j.tokens[strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")]
			j.mu.Unlock()
			if !ok {
				fail(w, 401, "unauthenticated", nil)
				return
			}
			h(w, r)
		}
	}
	mux.HandleFunc("GET /v1/auth/me", signedIn(func(w http.ResponseWriter, _ *http.Request) {
		data(w, map[string]any{"id": "u1", "name": "Dewi", "email": "dewi@contoh.id", "permissions": []string{"admin"}})
	}))
	mux.HandleFunc("GET /v1/seen", signedIn(func(w http.ResponseWriter, r *http.Request) {
		j.mu.Lock()
		j.Seen = r.Header.Clone()
		j.mu.Unlock()
		http.SetCookie(w, &http.Cookie{Name: "jahat", Value: "1"})
		data(w, map[string]string{"query": r.URL.RawQuery})
	}))
	mux.HandleFunc("GET /v1/halaman", signedIn(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte("<script>parent.jahat = 1</script>"))
	}))
	mux.HandleFunc("POST /v1/auth/logout", signedIn(func(w http.ResponseWriter, r *http.Request) {
		j.mu.Lock()
		delete(j.tokens, strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
		j.mu.Unlock()
		data(w, map[string]any{"logout_url": "https://logto.contoh.id/keluar"})
	}))
	mux.HandleFunc("GET /v1/approvals", signedIn(func(w http.ResponseWriter, _ *http.Request) {
		j.mu.Lock()
		defer j.mu.Unlock()
		data(w, append([]map[string]any{}, j.approvals...))
	}))
	mux.HandleFunc("POST /v1/approvals/{id}/approve", signedIn(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Always   bool   `json:"always"`
			ReturnTo string `json:"return_to"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		fail(w, 403, "confirmation_required", map[string]string{"confirmation_url": j.URL + "/konfirmasi?back=" + url.QueryEscape(in.ReturnTo)})
	}))
	mux.HandleFunc("GET /konfirmasi", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, r.URL.Query().Get("back")+"?confirmation_code=benar", http.StatusFound)
	})
	mux.HandleFunc("POST /v1/auth/app/confirm", signedIn(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Code string `json:"confirmation_code"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		if in.Code != "benar" {
			fail(w, 400, "invalid_code", nil)
			return
		}
		j.mu.Lock()
		j.Confirmed++
		j.mu.Unlock()
		data(w, nil)
	}))
	mux.HandleFunc("GET /v1/events", signedIn(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		j.mu.Lock()
		j.sockets[c] = true
		j.mu.Unlock()
		_ = c.Write(r.Context(), websocket.MessageText, []byte(`{"type":"ready"}`))
		<-c.CloseRead(context.Background()).Done()
		j.mu.Lock()
		delete(j.sockets, c)
		j.mu.Unlock()
	}))
	j.Server = httptest.NewServer(mux)
	t.Cleanup(func() {
		j.Drop()
		j.Close()
	})
	return j
}

// Ask adds a waiting approval and tells it to everyone who listens.
func (j *Jentera) Ask(id string, expires time.Time) {
	j.set(map[string]any{"id": id, "status": "pending", "expires_at": expires, "server": map[string]string{"name": "web-1"}})
}

// Answer ends an approval.
func (j *Jentera) Answer(id string) {
	j.set(map[string]any{"id": id, "status": "approved", "expires_at": time.Now().Add(time.Hour)})
}

func (j *Jentera) set(a map[string]any) {
	j.mu.Lock()
	defer j.mu.Unlock()
	kept := j.approvals[:0]
	for _, o := range j.approvals {
		if o["id"] != a["id"] {
			kept = append(kept, o)
		}
	}
	if j.approvals = kept; a["status"] == "pending" {
		j.approvals = append(kept, a)
	}
	raw, _ := json.Marshal(map[string]any{"type": "approval.updated", "data": a})
	for c := range j.sockets {
		_ = c.Write(context.Background(), websocket.MessageText, raw)
	}
}

// Drop breaks every open connection for events.
func (j *Jentera) Drop() {
	j.mu.Lock()
	defer j.mu.Unlock()
	for c := range j.sockets {
		_ = c.CloseNow()
	}
}

// EndLogins ends every login, as an admin or another device can.
func (j *Jentera) EndLogins() {
	j.mu.Lock()
	defer j.mu.Unlock()
	clear(j.tokens)
	for c := range j.sockets {
		_ = c.Close(4401, "")
	}
}

// Do runs f while nothing else reads or changes the fields.
func (j *Jentera) Do(f func()) {
	j.mu.Lock()
	defer j.mu.Unlock()
	f()
}

func data(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"message": "ok", "data": v})
}

func fail(w http.ResponseWriter, status int, code string, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": code, "message": "pesan " + code, "data": v})
}
