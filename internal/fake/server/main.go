// The pretend Jentera as a program, for a test of the installed app: it opens a terminal
// on every computer that connects, and types what its arguments say. With JENTERA_DATA it
// also repeats what AI apps say to the app that keeps its data there.
package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"time"

	"github.com/alphanusa/public_jentera_desktop/internal/fake"
	"github.com/alphanusa/public_jentera_desktop/stdio"
)

func main() {
	j := fake.Start()
	j.Do(func() {
		j.Opened = func(t *fake.Terminal) {
			for _, line := range os.Args[1:] {
				// The shell shows its prompt first.
				time.Sleep(3 * time.Second)
				if err := t.Type(line); err != nil {
					fmt.Println("gagal mengetik:", err)
				}
			}
			for seen := 0; ; time.Sleep(time.Second) {
				if text := t.Text(); len(text) > seen {
					fmt.Printf("terminal %q\n", text[seen:])
					seen = len(text)
				}
			}
		}
	})
	if dir := os.Getenv("JENTERA_DATA"); dir != "" {
		repeat := func(_ context.Context, app io.ReadWriteCloser) error {
			_, err := io.Copy(app, app)
			return err
		}
		if _, err := stdio.Serve(dir, repeat, slog.Default()); err != nil {
			fmt.Println("gagal menunggu aplikasi AI:", err)
		}
	}
	fmt.Println("alamat", j.URL)
	select {}
}
