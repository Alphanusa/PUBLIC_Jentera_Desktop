package main

import (
	"context"
	"crypto/rand"
	"embed"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"os/user"
	"path/filepath"
	"runtime"
	"sync/atomic"

	"github.com/alphanusa/public_jentera_agent/windows/agent"
	"github.com/alphanusa/public_jentera_be/local"

	"github.com/alphanusa/public_jentera_desktop/gateway"
	"github.com/alphanusa/public_jentera_desktop/shell"
	"github.com/alphanusa/public_jentera_desktop/stdio"
	"github.com/alphanusa/public_jentera_desktop/workspace"
)

var (
	//go:embed all:frontend/build
	screens embed.FS
	//go:embed all:ui/dist
	bar embed.FS
	// The release that the Local workspace installs on servers (see scripts/build).
	//go:embed all:build/agent
	serverAgent embed.FS

	// version is set by the build.
	version = "dev"
)

// releases says which version of this app is the newest.
const releases = "https://api.github.com/repos/alphanusa/public_jentera_desktop/releases/latest"

// start runs everything but the window. Call stop after the window is gone.
func start(dir string, native shell.Native, secrets gateway.Secrets, log *slog.Logger) (running *shell.Shell, stop func(), err error) {
	store, err := workspace.Open(filepath.Join(dir, "workspace.json"))
	if err != nil {
		return nil, nil, err
	}
	computer, _ := os.Hostname()
	device := "Jentera Desktop"
	if computer != "" {
		device += " di " + computer
	}
	options := shell.Options{
		Store: store, Secrets: secrets, Native: native,
		Bar: sub(bar, "ui/dist"), Screens: sub(screens, "frontend/build"),
		Computer: computer, Releases: releases, EditDir: filepath.Join(dir, "edit"),
		Device: device, System: runtime.GOOS, Version: version, Log: log,
	}
	stopLocal, stopAgent, stopMCP := func() {}, func() {}, func() {}
	// The Local workspace starts first, and has nothing to say to a user without a window.
	var window atomic.Pointer[shell.Shell]
	jentera, err := startLocal(filepath.Join(dir, "lokal"), computer, secrets, &window)
	if err != nil {
		log.Error("the Local workspace did not start", "error", err)
		options.LocalProblem = "Workspace Lokal tidak bisa dibuka: " + err.Error()
	} else {
		options.Local = jentera
		stopLocal = func() {
			if err := jentera.Close(); err != nil {
				log.Error("closing the Local workspace failed", "error", err)
			}
		}
	}
	control, stopControl, err := startAgent(filepath.Join(dir, "komputer"), secrets, log)
	switch {
	case control != nil:
		stopAgent, options.Agent, options.Risks = stopControl, control, agent.FindRisks
		options.Logins = logins{local.Logins(func(ctx context.Context, c local.Command) int { return control.Run(ctx, agent.Command(c)) })}
		if err != nil {
			options.AgentProblem = shell.Sentence(err)
		}
	case err != nil:
		log.Error("this computer can not be controlled", "error", err)
	}
	running, err = shell.Start(options)
	if err != nil {
		stopAgent()
		stopLocal()
		return nil, nil, err
	}
	window.Store(running)
	if jentera != nil {
		if stop, err := stdio.Serve(dir, jentera.ServeApp, log); err != nil {
			log.Error("AI apps can not connect", "error", err)
		} else {
			stopMCP = stop
		}
	}
	return running, func() {
		stopMCP()
		running.Close()
		stopAgent()
		stopLocal()
	}, nil
}

// dataDir is where this app keeps everything but its secrets. It stays on this computer,
// so not in a folder that Windows copies between computers.
func dataDir() (string, error) {
	if dir := os.Getenv("JENTERA_DATA"); dir != "" {
		return dir, nil
	}
	switch runtime.GOOS {
	case "windows":
		dir, err := os.UserCacheDir()
		return filepath.Join(dir, "Jentera"), err
	case "darwin":
		dir, err := os.UserConfigDir()
		return filepath.Join(dir, "Jentera"), err
	}
	if dir := os.Getenv("XDG_DATA_HOME"); filepath.IsAbs(dir) {
		return filepath.Join(dir, "jentera"), nil
	}
	home, err := os.UserHomeDir()
	return filepath.Join(home, ".local", "share", "jentera"), err
}

func sub(files fs.FS, dir string) fs.FS {
	inside, err := fs.Sub(files, dir)
	if err != nil {
		panic(err) // The path is a constant.
	}
	return inside
}

const localKey = "kunci-lokal"

// startLocal starts the Jentera of the Local workspace, whose data is in dir.
func startLocal(dir, computer string, secrets gateway.Secrets, window *atomic.Pointer[shell.Shell]) (*local.Jentera, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	key, err := secrets.Get(localKey)
	if errors.Is(err, gateway.ErrNoSecret) {
		_, err = os.Stat(filepath.Join(dir, "jentera.db"))
		switch {
		case err == nil:
			// Another key could not read the SSH keys of the servers that are in there.
			return nil, errors.New("kuncinya tidak ada lagi di penyimpanan aman komputer ini. Untuk mulai dari awal, tutup aplikasi lalu hapus folder " + dir)
		case errors.Is(err, fs.ErrNotExist):
			key = rand.Text() + rand.Text()
			err = secrets.Set(localKey, key)
		}
	}
	if err != nil {
		return nil, errors.New("penyimpanan aman komputer ini tidak bisa dipakai. " + err.Error())
	}
	program, err := os.Executable()
	if err != nil {
		return nil, err
	}
	tell := func(kind, title, body, path string) {
		if w := window.Load(); w != nil {
			w.Tell(shell.Notification{Kind: kind, Title: title, Body: body, Workspace: workspace.LocalID, Path: path})
		}
	}
	return local.Start(local.Options{
		Dir: dir, Key: key, Agent: sub(serverAgent, "build/agent"), Name: computer, User: person(),
		AppCommand: `"` + program + `" ` + stdio.Command,
		Asked: func(path string) {
			tell("", "Aplikasi AI ingin memakai Jentera", "Buka Jentera untuk mengizinkan atau menolaknya", path)
			if w := window.Load(); w != nil {
				w.Open(workspace.LocalID, path)
			}
		},
		Notify: tell,
	})
}

// logins are those of Codex and Claude Code on this computer.
type logins struct {
	here interface {
		Look(ctx context.Context, places []local.Place) (map[local.Place]local.Login, error)
		Login(ctx context.Context, at local.Place, code <-chan string, show func(link string)) error
		Logout(ctx context.Context, at local.Place) error
	}
}

func (l logins) Look(ctx context.Context, places []shell.Place) (map[shell.Place]shell.Login, error) {
	ask := make([]local.Place, len(places))
	for i, at := range places {
		ask[i] = local.Place(at)
	}
	found, err := l.here.Look(ctx, ask)
	all := make(map[shell.Place]shell.Login, len(found))
	for at, login := range found {
		all[shell.Place(at)] = shell.Login(login)
	}
	return all, err
}

func (l logins) Login(ctx context.Context, at shell.Place, code <-chan string, show func(link string)) error {
	return l.here.Login(ctx, local.Place(at), code, show)
}

func (l logins) Logout(ctx context.Context, at shell.Place) error {
	return l.here.Logout(ctx, local.Place(at))
}

// person is the name of whoever uses this account.
func person() string {
	if u, err := user.Current(); err == nil {
		if u.Name != "" {
			return u.Name
		}
		return u.Username
	}
	return "Kamu"
}

// agentSecrets keeps the keys with which this computer proves itself to workspaces.
type agentSecrets struct{ gateway.Secrets }

func (s agentSecrets) Get(name string) (string, error) {
	value, err := s.Secrets.Get(name)
	return value, noSecret(err)
}

func (s agentSecrets) Delete(name string) error { return noSecret(s.Secrets.Delete(name)) }

func noSecret(err error) error {
	if errors.Is(err, gateway.ErrNoSecret) {
		return agent.ErrNoSecret
	}
	return err
}

// startAgent connects this computer to the workspaces that may control it. It returns nil
// where that is not possible, and an agent with an error when it can not connect now.
func startAgent(dir string, secrets gateway.Secrets, log *slog.Logger) (a *agent.Agent, stop func(), err error) {
	if !agent.Supported() {
		return nil, nil, nil
	}
	program, err := os.Executable()
	if err != nil {
		return nil, nil, err
	}
	a, err = agent.New(agent.Options{Dir: dir, HelperDir: filepath.Dir(program), Version: version, Secrets: agentSecrets{secrets}, Logger: log})
	if err != nil {
		return nil, nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	err = a.Start(ctx)
	if err == nil {
		// Each workspace has a switch of its own. This one fails when the app runs as
		// administrator, which would give the AI those rights too.
		err = a.SetEnabled(true)
	}
	return a, func() { cancel(); a.Wait() }, err
}
