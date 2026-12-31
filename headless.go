//go:build headless

// The app without a window, a tray, or the system's secret storage, for tests that drive
// its pages with a browser: go build -tags headless. It prints the address of the window,
// and the addresses that the app would open in the browser, one per line. Lines on its
// input do what the tray does: "tanya <dialog> [workspace]" or "keluar". "folder [path]"
// answers the next question for a folder or a program.
package main

import (
	"bufio"
	"fmt"
	"log/slog"
	"os"
	"strings"

	"github.com/alphanusa/public_jentera_desktop/internal/fake"
	"github.com/alphanusa/public_jentera_desktop/shell"
)

type headless struct {
	autostart bool
	folder    chan string
	quit      chan struct{}
}

func (*headless) OpenBrowser(address string) error { fmt.Println("browser", address); return nil }
func (*headless) ShowWindow()                      { fmt.Println("jendela") }
func (*headless) Focused() bool                    { return false }
func (*headless) Notify(n shell.Notification)      { fmt.Println("notifikasi", n.Title) }
func (h *headless) Autostart() bool                { return h.autostart }
func (h *headless) SetAutostart(on bool) error     { h.autostart = on; return nil }
func (h *headless) PickFolder(_, start string) (string, error) {
	fmt.Println("pilih", start)
	return <-h.folder, nil
}
func (h *headless) PickProgram(string) (string, error) { return h.PickFolder("", "program") }
func (h *headless) Window(action string) {
	fmt.Println("tombol", action)
	if action == "quit" {
		close(h.quit)
	}
}

func main() {
	if relay() {
		return
	}
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	slog.SetDefault(log)
	h := &headless{folder: make(chan string), quit: make(chan struct{})}
	dir, err := dataDir()
	if err != nil {
		log.Error("Jentera has no folder", "error", err)
		os.Exit(1)
	}
	running, stop, err := start(dir, h, &fake.Secrets{}, log)
	if err != nil {
		log.Error("Jentera did not start", "error", err)
		os.Exit(1)
	}
	defer stop()
	fmt.Println("alamat", running.Address())
	go func() {
		input := bufio.NewScanner(os.Stdin)
		for input.Scan() {
			switch words := append(strings.Fields(input.Text()), "", "", ""); words[0] {
			case "tanya":
				running.Ask(words[1], words[2])
			case "folder":
				h.folder <- words[1]
			case "keluar":
				running.Quit()
			}
		}
	}()
	<-h.quit
}
