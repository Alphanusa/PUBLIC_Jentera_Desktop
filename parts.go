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

	"github.com/alphanusa/public_jentera_agent/windows/agent"
	"github.com/alphanusa/public_jentera_be/local"

	"github.com/alphanusa/public_jentera_desktop/gateway"
	"github.com/alphanusa/public_jentera_desktop/shell"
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
		Computer: computer, Releases: releases,
		Device: device, System: runtime.GOOS, Version: version, Log: log,
	}
	stopLocal, stopAgent := func() {}, func() {}
	jentera, err := startLocal(filepath.Join(dir, "lokal"), computer, secrets)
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
		stopAgent, options.Agent = stopControl, control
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
	return running, func() {
		running.Close()
		stopAgent()
		stopLocal()
	}, nil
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
func startLocal(dir, computer string, secrets gateway.Secrets) (*local.Jentera, error) {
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
	return local.Start(local.Options{Dir: dir, Key: key, Agent: sub(serverAgent, "build/agent"), Name: computer, User: person()})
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
	// The agent itself also runs elsewhere, but only for tests.
	if !agent.Supported() && os.Getenv("JENTERA_TEST_KOMPUTER") == "" {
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
