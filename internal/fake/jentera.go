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
	"golang.org/x/crypto/ssh"
)

// Jentera is the server and what it has seen.
type Jentera struct {
	*httptest.Server

	mu        sync.Mutex
	Version   string
	challenge string
	back      string
	state     string
	tokens    map[string]bool
	approvals []map[string]any
	access    []map[string]any
	servers   []Server
	sockets   map[*websocket.Conn]bool
	// Confirmed counts the confirmations that arrived with the right code.
	Confirmed int
	// Seen are the headers of the last request to /v1/seen.
	Seen http.Header
	// Opened hears of every terminal that this server opens on a computer that connects.
	Opened func(*Terminal)
	keys   map[string]ssh.PublicKey
	files  files
}

// New starts a server that stops with the test.
func New(t testing.TB) *Jentera {
	j := Start()
	t.Cleanup(func() {
		j.Drop()
		j.Close()
	})
	return j
}

// Start starts a server outside a test.
func Start() *Jentera {
	j := &Jentera{Version: "0.2.0", tokens: map[string]bool{}, sockets: map[*websocket.Conn]bool{}, keys: map[string]ssh.PublicKey{}}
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
	mux.HandleFunc("GET /v1/servers", signedIn(func(w http.ResponseWriter, _ *http.Request) {
		j.mu.Lock()
		defer j.mu.Unlock()
		data(w, append([]Server{}, j.servers...))
	}))
	mux.HandleFunc("GET /v1/servers/{id}", signedIn(func(w http.ResponseWriter, r *http.Request) {
		j.mu.Lock()
		defer j.mu.Unlock()
		for _, one := range j.servers {
			if one.ID == r.PathValue("id") {
				data(w, one)
				return
			}
		}
		fail(w, 404, "not_found", nil)
	}))
	mux.HandleFunc("PATCH /v1/servers/{id}", signedIn(func(w http.ResponseWriter, r *http.Request) {
		var in Server
		_ = json.NewDecoder(r.Body).Decode(&in)
		for _, one := range j.Servers() {
			switch {
			case one.ID != r.PathValue("id") && one.Name == in.Name:
				fail(w, 409, "name_taken", nil)
				return
			case one.ID == r.PathValue("id"):
				one.Name, one.Description = in.Name, in.Description
				defer j.SetServer(one)
			}
		}
		data(w, nil)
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
	mux.HandleFunc("GET /v1/access-requests", signedIn(func(w http.ResponseWriter, _ *http.Request) {
		j.mu.Lock()
		defer j.mu.Unlock()
		data(w, append([]map[string]any{}, j.access...))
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
	mux.HandleFunc("GET /v1/servers/{id}/files/content", signedIn(j.files.read))
	mux.HandleFunc("PUT /v1/servers/{id}/files/content", signedIn(j.files.write))
	mux.HandleFunc("GET /v1/skills/{id}/files/content", signedIn(j.files.read))
	mux.HandleFunc("PUT /v1/skills/{id}/files/content", signedIn(j.files.write))
	mux.HandleFunc("POST /v1/servers", signedIn(j.register))
	mux.HandleFunc("GET /v1/agent/connect", j.connect)
	// For tests in another process, which can not call Ask.
	mux.HandleFunc("POST /uji/izin/{id}", func(w http.ResponseWriter, r *http.Request) {
		j.Ask(r.PathValue("id"), time.Now().Add(5*time.Minute))
		data(w, nil)
	})
	j.Server = httptest.NewServer(mux)
	return j
}

// Ask adds a waiting approval and tells it to everyone who listens.
func (j *Jentera) Ask(id string, expires time.Time) {
	j.set(map[string]any{"id": id, "status": "pending", "expires_at": expires, "server": map[string]string{"name": "web-1"}})
}

// Want adds a request of an AI app to use a server, and tells everyone who listens.
func (j *Jentera) Want(id string) {
	j.mu.Lock()
	defer j.mu.Unlock()
	name := func(n string) map[string]string { return map[string]string{"name": n} }
	j.access = append(j.access, map[string]any{"id": id, "kind": "server", "status": "pending", "connection": name("ChatGPT"), "server": name("web-1")})
	j.tell("access_request.updated", map[string]string{"id": id})
}

// Notify sends a notification to everyone who listens.
func (j *Jentera) Notify(kind, path string) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.tell("notification", map[string]string{"type": kind, "title": "Agent selesai", "body": "claude di web-1", "path": path})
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
	j.tell("approval.updated", a)
}

// tell sends an event to everyone who listens, with j.mu held.
func (j *Jentera) tell(event string, about any) {
	raw, _ := json.Marshal(map[string]any{"type": event, "data": about})
	for c := range j.sockets {
		_ = c.Write(context.Background(), websocket.MessageText, raw)
	}
}

// Server is a server or computer.
type Server struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Platform    string `json:"platform"`
	Status      string `json:"status"`
}

// Servers returns the servers and computers.
func (j *Jentera) Servers() []Server {
	j.mu.Lock()
	defer j.mu.Unlock()
	return append([]Server{}, j.servers...)
}

// SetServer adds or changes a server and tells it to everyone who listens.
func (j *Jentera) SetServer(one Server) {
	j.mu.Lock()
	defer j.mu.Unlock()
	kept := []Server{one}
	for _, o := range j.servers {
		if o.ID != one.ID {
			kept = append(kept, o)
		}
	}
	j.servers = kept
	raw, _ := json.Marshal(map[string]any{"type": "server.updated", "data": one})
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
