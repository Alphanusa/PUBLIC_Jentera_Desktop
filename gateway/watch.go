package gateway

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"math/rand/v2"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/coder/websocket"
)

// APIVersion is the version of Jentera's API that the screens in this app were made for.
const APIVersion = "0.2.0"

// Info is how a Jentera introduces itself.
type Info struct {
	Name       string `json:"name"`
	APIVersion string `json:"api_version"`
}

// Errors of Probe, for the person who typed the address.
var (
	ErrNotJentera  = errors.New("Alamat itu bukan Jentera, atau versinya belum mendukung aplikasi")
	ErrServerOld   = errors.New("Jentera di workspace ini versi lama. Minta admin memperbaruinya")
	ErrAppOld      = errors.New("Jentera di workspace ini memakai versi yang lebih baru dari aplikasi ini. Perbarui aplikasinya")
	ErrUnreachable = errors.New("Alamat itu tidak bisa dihubungi. Cek ejaan alamat dan internetmu")
)

// Probe asks an address whether it is a Jentera that this app can work with.
func Probe(ctx context.Context, transport http.RoundTripper, address string) (Info, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, address+"/v1/info", nil)
	if err != nil {
		return Info{}, err
	}
	client := &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	var info Info
	if err := Do(client, r, &info); err != nil {
		var failed *url.Error
		if errors.As(err, &failed) {
			return Info{}, errors.Join(ErrUnreachable, err)
		}
		return Info{}, errors.Join(ErrNotJentera, err)
	}
	return info, compatible(info.APIVersion)
}

// compatible allows servers that are newer in ways that do not break this app: before
// version 1 those are the same major version with at least this minor version.
func compatible(version string) error {
	theirs, ok := parts(version)
	ours, _ := parts(APIVersion)
	switch {
	case !ok:
		return ErrNotJentera
	case theirs[0] > ours[0]:
		return ErrAppOld
	case theirs[0] < ours[0] || theirs[1] < ours[1]:
		return ErrServerOld
	}
	return nil
}

func parts(version string) (n [2]int, ok bool) {
	fields := strings.Split(version, ".")
	if len(fields) < 2 {
		return n, false
	}
	for i := range n {
		v, err := strconv.Atoi(fields[i])
		if err != nil {
			return n, false
		}
		n[i] = v
	}
	return n, true
}

// Approval is the part of a sudo request that the bar and the notifications need.
type Approval struct {
	ID        string    `json:"id"`
	Status    string    `json:"status"`
	ExpiresAt time.Time `json:"expires_at"`
	Server    struct {
		Name string `json:"name"`
	} `json:"server"`
}

// Named is something with a name that the user or an AI gave it.
type Named struct {
	Name string `json:"name"`
}

// Access is the part of a request of an AI app for more access that the notifications need.
type Access struct {
	ID         string  `json:"id"`
	Kind       string  `json:"kind"`
	Status     string  `json:"status"`
	Connection Named   `json:"connection"`
	Server     *Named  `json:"server"`
	Session    *Named  `json:"session"`
	TaskList   *Named  `json:"task_list"`
	Folder     *string `json:"folder"`
}

// Notice is a notification, as the server also sends it to phones.
type Notice struct {
	Kind  string `json:"type"`
	Title string `json:"title"`
	Body  string `json:"body"`
	// Path is a page of the screens, or empty.
	Path string `json:"path"`
}

func (a Approval) waits() bool { return a.Status == "pending" && time.Now().Before(a.ExpiresAt) }

// watch follows the workspace's events until the user signs out or the app stops.
func (g *Gateway) watch() {
	ctx, cancel := context.WithCancel(g.ctx)
	g.mu.Lock()
	if g.watching != nil {
		g.watching()
	}
	g.watching = cancel
	g.mu.Unlock()
	go func() {
		for failures := 0; ctx.Err() == nil; failures++ {
			started := time.Now()
			wait := g.follow(ctx)
			g.set(ctx, func(s *State) { s.Connected = false })
			if time.Since(started) > time.Minute {
				failures = 0
			}
			if wait == 0 {
				wait = min(time.Minute, time.Second<<min(failures, 6))
				wait = wait/2 + rand.N(wait/2)
			}
			select {
			case <-ctx.Done():
			case <-time.After(wait):
			}
		}
	}()
}

// set changes the state unless the login it belongs to has ended.
func (g *Gateway) set(ctx context.Context, change func(*State)) {
	g.mu.Lock()
	before := g.state
	if ctx.Err() == nil {
		change(&g.state)
	}
	changed := g.state != before
	g.mu.Unlock()
	if changed {
		g.o.Changed()
	}
}

// inside matches a path in the screens. The screens follow it as a link, so another address or a
// script must not get there.
var inside = regexp.MustCompile(`^/([^/\\]|$)`)

// follow holds one connection. It returns how long to wait before the next, or zero for
// the usual delay.
func (g *Gateway) follow(ctx context.Context) time.Duration {
	if !g.o.NoLogin {
		_, err := Probe(ctx, g.o.Transport, strings.TrimSuffix(g.upstream.String(), "/"))
		if errors.Is(err, ErrServerOld) || errors.Is(err, ErrAppOld) {
			g.set(ctx, func(s *State) { s.Problem = err.Error() })
			return 5 * time.Minute
		}
		if err != nil {
			return 0
		}
	}
	header := http.Header{}
	if token := g.currentToken(); token != "" {
		header.Set("Authorization", "Bearer "+token)
	}
	address := *g.upstream
	target, err := address.Parse("/v1/events")
	if err != nil {
		return 0
	}
	socket, answer, err := websocket.Dial(ctx, target.String(), &websocket.DialOptions{HTTPClient: g.client, HTTPHeader: header})
	if err != nil {
		switch {
		case answer == nil:
			return 0
		case answer.StatusCode == http.StatusUnauthorized:
			g.signOut(header, "")
		case answer.StatusCode == http.StatusForbidden:
			// The user may open Jentera but not see anything that is worth an event.
			g.set(ctx, func(s *State) { s.Connected, s.Problem = true, "" })
			return 5 * time.Minute
		}
		return 0
	}
	defer func() { _ = socket.CloseNow() }()
	socket.SetReadLimit(1 << 20)
	go keepAlive(ctx, socket)
	for {
		_, raw, err := socket.Read(ctx)
		if err != nil {
			if websocket.CloseStatus(err) == 4401 {
				g.signOut(header, "")
			}
			return 0
		}
		var event struct {
			Type string          `json:"type"`
			Data json.RawMessage `json:"data"`
		}
		if json.Unmarshal(raw, &event) != nil {
			continue
		}
		switch event.Type {
		case "ready":
			if !g.reload(ctx) {
				return 0
			}
			g.set(ctx, func(s *State) { s.Connected, s.Problem = true, "" })
		case "approval.updated":
			var a Approval
			if json.Unmarshal(event.Data, &a) == nil {
				g.apply(ctx, false, a)
			}
		case "access_request.updated":
			g.wanted(ctx)
		case "notification":
			var n Notice
			// Approvals and access are told above, also those from before this connection.
			if json.Unmarshal(event.Data, &n) == nil && n.Kind != "approval" {
				if !inside.MatchString(n.Path) {
					n.Path = ""
				}
				g.o.Noticed(n)
			}
		case "server.updated":
			var one Server
			if json.Unmarshal(event.Data, &one) == nil {
				g.o.Servers(map[string]string{one.ID: one.Name})
			}
		}
	}
}

// keepAlive notices a connection that died without a word, such as after sleep.
func keepAlive(ctx context.Context, socket *websocket.Conn) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(30 * time.Second):
		}
		ping, cancel := context.WithTimeout(ctx, 15*time.Second)
		err := socket.Ping(ping)
		cancel()
		if err != nil {
			_ = socket.CloseNow()
			return
		}
	}
}

// Server is a server or computer in the workspace, as far as the app itself needs it.
type Server struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Platform string `json:"platform"`
	// Agent says that the server is a computer that connects by itself, as this one.
	Agent  bool   `json:"agent"`
	Status string `json:"status"`
}

// reload reads the waiting approvals and the names of servers, because events are not kept while disconnected.
func (g *Gateway) reload(ctx context.Context) bool {
	var list []Approval
	err := allowed(g.call(ctx, http.MethodGet, "/v1/approvals?status=pending&size=1000", nil, &list))
	if err != nil {
		g.o.Log.Warn("reading the approvals failed", "workspace", g.o.ID, "error", err)
		return false
	}
	g.apply(ctx, true, list...)
	g.wanted(ctx)
	var servers []Server
	if err := allowed(g.call(ctx, http.MethodGet, "/v1/servers", nil, &servers)); err != nil {
		g.o.Log.Warn("reading the servers failed", "workspace", g.o.ID, "error", err)
		return false
	}
	names := map[string]string{}
	for _, one := range servers {
		names[one.ID] = one.Name
	}
	g.o.Servers(names)
	var me struct{ Name, Email string }
	if err := g.call(ctx, http.MethodGet, "/v1/auth/me", nil, &me); err != nil {
		g.o.Log.Warn("reading the user failed", "workspace", g.o.ID, "error", err)
	} else {
		g.set(ctx, func(s *State) { s.User = cmp.Or(me.Email, me.Name) })
	}
	return true
}

// wanted tells of the requests for access that are new, which the event does not describe.
func (g *Gateway) wanted(ctx context.Context) {
	if g.o.NoLogin {
		return
	}
	var list []Access
	if err := allowed(g.call(ctx, http.MethodGet, "/v1/access-requests", nil, &list)); err != nil {
		g.o.Log.Warn("reading the requests for access failed", "workspace", g.o.ID, "error", err)
		return
	}
	g.mu.Lock()
	list = slices.DeleteFunc(list, func(a Access) bool {
		if ctx.Err() != nil || a.Status != "pending" || g.told[a.ID] {
			return true
		}
		g.told[a.ID] = true
		return false
	})
	g.mu.Unlock()
	if len(list) > 0 {
		g.o.Wanted(list)
	}
}

// allowed takes away the error that says that the user may not see something.
func allowed(err error) error {
	var refused *Refusal
	if errors.As(err, &refused) && refused.Status == http.StatusForbidden {
		return nil
	}
	return err
}

// apply takes in approvals, as the whole list or as single changes.
func (g *Gateway) apply(ctx context.Context, whole bool, list ...Approval) {
	var fresh []Approval
	g.mu.Lock()
	if ctx.Err() != nil {
		g.mu.Unlock()
		return
	}
	if whole {
		clear(g.approvals)
	}
	for _, a := range list {
		if !a.waits() {
			delete(g.approvals, a.ID)
			continue
		}
		g.approvals[a.ID] = a
		if !g.told[a.ID] {
			g.told[a.ID] = true
			fresh = append(fresh, a)
		}
	}
	g.nextExpiry()
	g.mu.Unlock()
	g.o.Changed()
	if len(fresh) > 0 {
		g.o.Asked(fresh)
	}
}

// nextExpiry updates the count when the first approval runs out, with g.mu held.
func (g *Gateway) nextExpiry() {
	if g.expiry != nil {
		g.expiry.Stop()
	}
	var first time.Time
	for _, a := range g.approvals {
		if a.waits() && (first.IsZero() || a.ExpiresAt.Before(first)) {
			first = a.ExpiresAt
		}
	}
	if first.IsZero() {
		return
	}
	g.expiry = time.AfterFunc(time.Until(first)+50*time.Millisecond, func() {
		if g.ctx.Err() != nil {
			return
		}
		g.mu.Lock()
		g.nextExpiry()
		g.mu.Unlock()
		g.o.Changed()
	})
}
