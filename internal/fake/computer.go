package fake

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"

	"github.com/coder/websocket"
	"golang.org/x/crypto/ssh"
)

// Terminal is a terminal that this server opened on a computer.
type Terminal struct {
	in io.Writer

	mu  sync.Mutex
	out bytes.Buffer
}

// Write keeps what the terminal shows.
func (t *Terminal) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.out.Write(p)
}

// Text is everything that the terminal showed.
func (t *Terminal) Text() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.out.String()
}

// Type types a line, as an AI does.
func (t *Terminal) Type(line string) error {
	_, err := io.WriteString(t.in, line+"\r")
	return err
}

// login is the key with which this server signs in on computers.
var login = func() ssh.Signer {
	signer, err := ssh.NewSignerFromKey(ed25519.NewKeyFromSeed(make([]byte, ed25519.SeedSize)))
	if err != nil {
		panic(err) // The key is a constant.
	}
	return signer
}()

func (j *Jentera) register(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Server
		PublicKey string `json:"public_key"`
	}
	_ = json.NewDecoder(r.Body).Decode(&in)
	key, _, _, _, err := ssh.ParseAuthorizedKey([]byte(in.PublicKey))
	if err != nil || in.Name == "" {
		fail(w, 422, "validation_failed", nil)
		return
	}
	for _, one := range j.Servers() {
		if one.Name == in.Name {
			fail(w, 409, "name_taken", nil)
			return
		}
	}
	in.ID, in.Status = "komputer-"+in.Name, "disconnected"
	j.mu.Lock()
	j.keys[in.ID] = key
	j.mu.Unlock()
	j.SetServer(in.Server)
	data(w, map[string]any{"server": in.Server, "agent": map[string]string{
		"jentera_id": "uji", "jentera_name": "Jentera Uji", "server_id": in.ID,
		"login_key": strings.TrimSpace(string(ssh.MarshalAuthorizedKey(login.PublicKey()))),
	}})
}

// connect is the other end of the agent's connection: SSH inside a WebSocket, in which
// the computer is the SSH server.
func (j *Jentera) connect(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("server_id")
	j.mu.Lock()
	key, opened := j.keys[id], j.Opened
	j.mu.Unlock()
	if key == nil {
		fail(w, 404, "not_found", nil)
		return
	}
	socket, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer func() { _ = socket.CloseNow() }()
	conn, channels, requests, err := ssh.NewClientConn(websocket.NetConn(context.Background(), socket, websocket.MessageBinary), "komputer", &ssh.ClientConfig{
		User: "jentera", Auth: []ssh.AuthMethod{ssh.PublicKeys(login)},
		HostKeyCallback: func(_ string, _ net.Addr, got ssh.PublicKey) error {
			if !bytes.Equal(got.Marshal(), key.Marshal()) {
				return errors.New("another computer")
			}
			return nil
		},
	})
	if err != nil {
		return
	}
	client := ssh.NewClient(conn, channels, requests)
	control := client.HandleChannelOpen("jentera-control@jentera")
	go func() {
		for opening := range control {
			if channel, requests, err := opening.Accept(); err == nil {
				go ssh.DiscardRequests(requests)
				_ = channel.Close()
			}
		}
	}()
	j.setStatus(id, "connected")
	if opened != nil {
		if terminal, err := open(client); err == nil {
			go opened(terminal)
		}
	}
	_ = client.Wait()
	j.setStatus(id, "disconnected")
}

func (j *Jentera) setStatus(id, status string) {
	for _, one := range j.Servers() {
		if one.ID == id {
			one.Status = status
			j.SetServer(one)
		}
	}
}

func open(client *ssh.Client) (*Terminal, error) {
	session, err := client.NewSession()
	if err != nil {
		return nil, err
	}
	t := &Terminal{}
	session.Stdout, session.Stderr = t, t
	if t.in, err = session.StdinPipe(); err != nil {
		return nil, err
	}
	if err := session.RequestPty("xterm-256color", 30, 100, ssh.TerminalModes{}); err != nil {
		return nil, err
	}
	return t, session.Start(`jentera-terminal-open {"id":"sesi-1","name":"Build aplikasi Windows","purpose":"Mencoba installer baru","holder":"Dewi"}`)
}
