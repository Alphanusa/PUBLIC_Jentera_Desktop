package stdio

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"
)

// upper is an app that answers each line in capitals.
func upper(_ context.Context, app io.ReadWriteCloser) error {
	lines := bufio.NewScanner(app)
	for lines.Scan() {
		if _, err := io.WriteString(app, strings.ToUpper(lines.Text())+"\n"); err != nil {
			return err
		}
	}
	return lines.Err()
}

func TestAppsTalkToTheRunningJentera(t *testing.T) {
	dir := t.TempDir()
	stop, err := Serve(dir, upper, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"satu\ndua\n", strings.Repeat(strings.Repeat("panjang", 5000)+"\n", 30)} {
		var out bytes.Buffer
		if err := Connect(dir, strings.NewReader(text), &out); err != nil || out.String() != strings.ToUpper(text) {
			t.Errorf("%d bytes gave %d bytes and %v", len(text), out.Len(), err)
		}
	}

	// An app that waits for its next message hears that Jentera quits.
	in, app := io.Pipe()
	defer func() { _ = app.Close() }()
	left := make(chan struct{})
	reader, out := io.Pipe()
	go func() { _ = Connect(dir, in, out); close(left) }()
	if _, err := io.WriteString(app, "halo\n"); err != nil {
		t.Fatal(err)
	}
	if line, err := bufio.NewReader(reader).ReadString('\n'); line != "HALO\n" {
		t.Fatalf("answer = %q, %v", line, err)
	}
	stop()
	select {
	case <-left:
	case <-time.After(5 * time.Second):
		t.Error("the app is still connected after Jentera quit")
	}

	// The next Jentera takes the place of the one before, however that ended.
	for range 2 {
		if stop, err = Serve(dir, upper, slog.New(slog.DiscardHandler)); err != nil {
			t.Fatal(err)
		}
	}
	stop()
}

func TestAppsHearThatJenteraIsNotOpen(t *testing.T) {
	var out bytes.Buffer
	err := Connect(t.TempDir(), strings.NewReader(`{"jsonrpc":"2.0","id":7,"method":"initialize"}`+"\n"), &out)
	if err == nil || !strings.Contains(err.Error(), "tidak terbuka") {
		t.Errorf("err = %v", err)
	}
	want := `{"error":{"code":-32000,"message":"Aplikasi Jentera tidak terbuka di komputer ini. Buka Jentera, lalu sambungkan lagi"},"id":7,"jsonrpc":"2.0"}`
	if got := strings.TrimSpace(out.String()); got != want {
		t.Errorf("answer = %s", got)
	}
}
