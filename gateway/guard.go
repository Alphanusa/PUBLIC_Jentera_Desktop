// Package gateway serves the screens of one workspace on a port of this computer, and
// passes their API requests on to that workspace's Jentera with the login added. The
// screens never see the login, and every workspace has its own origin, so the browser
// engine keeps them apart.
package gateway

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"net"
	"net/http"
)

const cookieName = "jentera_desktop"

// Guard keeps everything but the app's own window away from its ports. Other programs and
// other users of this computer can reach them too, and so can web pages in a browser.
type Guard struct{ key string }

// NewGuard makes a guard whose key lives as long as the app runs.
func NewGuard() *Guard { return &Guard{key: random()} }

// Query is what the first address of the window carries, to receive the cookie.
func (g *Guard) Query() string { return "key=" + g.key }

// Enter gives the cookie to a request that has the key in its address, and reports
// whether it did.
func (g *Guard) Enter(w http.ResponseWriter, r *http.Request) bool {
	if !g.matches(r.URL.Query().Get("key")) {
		return false
	}
	// Cookies ignore ports, so this one also opens the ports of the workspaces.
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: g.key, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
	http.Redirect(w, r, "/", http.StatusSeeOther)
	return true
}

// Allows reports whether r comes from the app's own window and, when it can change
// something, from a page of this same origin.
func (g *Guard) Allows(r *http.Request) bool {
	cookie, err := r.Cookie(cookieName)
	if err != nil || !g.matches(cookie.Value) {
		return false
	}
	reads := (r.Method == http.MethodGet || r.Method == http.MethodHead) && r.Header.Get("Upgrade") == ""
	return reads || r.Header.Get("Origin") == "http://"+r.Host
}

func (g *Guard) matches(key string) bool {
	return subtle.ConstantTimeCompare([]byte(key), []byte(g.key)) == 1
}

// Listen opens port on this computer only, or a free one when it is 0 or in use.
func Listen(port int) (net.Listener, int, error) {
	address := &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: port}
	l, err := net.ListenTCP("tcp4", address)
	if err != nil && port != 0 {
		address.Port = 0
		l, err = net.ListenTCP("tcp4", address)
	}
	if err != nil {
		return nil, 0, err
	}
	return l, l.Addr().(*net.TCPAddr).Port, nil
}

// random returns 256 unguessable bits that fit in an address.
func random() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b) // Never fails: it ends the program when the system has no randomness.
	return base64.RawURLEncoding.EncodeToString(b)
}

// WriteJSON answers with v.
func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// WriteError answers in the shape that Jentera's API uses, so the screens can show it.
func WriteError(w http.ResponseWriter, status int, code, message string) {
	WriteJSON(w, status, map[string]string{"error": code, "message": message})
}
