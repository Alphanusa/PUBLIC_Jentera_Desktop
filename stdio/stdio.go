// Package stdio lets AI apps on this computer reach the running app over MCP. An AI app
// starts "Jentera mcp" and talks to it over standard input and output. That program only
// connects the AI app to the Jentera that is already open, where the user allows it.
//
// The two meet at a socket in the folder of the app, which other users of this computer
// can not open.
package stdio

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Command is the argument that makes the program connect an AI app.
const Command = "mcp"

// stopTime is how long Serve waits for what AI apps still have running.
const stopTime = 2 * time.Second

var errNotOpen = errors.New("Aplikasi Jentera tidak terbuka di komputer ini. Buka Jentera, lalu sambungkan lagi")

func socket(dir string) string { return filepath.Join(dir, "mcp.sock") }

// Connect passes everything between an AI app and the Jentera that keeps its data in dir,
// until one of them stops.
func Connect(dir string, in io.Reader, out io.Writer) error {
	conn, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: socket(dir), Net: "unix"})
	if err != nil {
		return errors.Join(errNotOpen, err, refuse(in, out))
	}
	defer func() { _ = conn.Close() }()
	go func() {
		_, _ = io.Copy(conn, in)
		_ = conn.CloseWrite()
	}()
	_, err = io.Copy(out, conn)
	return err
}

// refuse answers the first message of an AI app, because most show that to their user and
// not what a program prints when it stops.
func refuse(in io.Reader, out io.Writer) error {
	line, err := bufio.NewReader(in).ReadBytes('\n')
	if err != nil {
		return err
	}
	var message struct {
		ID json.RawMessage `json:"id"`
	}
	if err := json.Unmarshal(line, &message); err != nil {
		return err
	}
	return json.NewEncoder(out).Encode(map[string]any{"jsonrpc": "2.0", "id": message.ID, "error": map[string]any{"code": -32000, "message": errNotOpen.Error()}})
}

// Serve hands every AI app that connects to serve, until stop. Only one Jentera runs with
// the data in dir, so a socket that is already there is left over.
func Serve(dir string, serve func(ctx context.Context, app io.ReadWriteCloser) error, log *slog.Logger) (stop func(), err error) {
	if err := os.Remove(socket(dir)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	listener, err := net.Listen("unix", socket(dir))
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	var open sync.WaitGroup
	open.Go(func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				if ctx.Err() == nil {
					log.Error("AI apps can no longer connect", "error", err)
				}
				return
			}
			open.Go(func() {
				defer func() { _ = conn.Close() }()
				defer context.AfterFunc(ctx, func() { _ = conn.Close() })()
				if err := serve(ctx, conn); err != nil && ctx.Err() == nil {
					log.Info("an AI app left", "error", err)
				}
			})
		}
	})
	return func() {
		cancel()
		_ = listener.Close()
		done := make(chan struct{})
		go func() { open.Wait(); close(done) }()
		select {
		case <-done:
		case <-time.After(stopTime):
			log.Warn("AI apps still had something running")
		}
	}, nil
}
