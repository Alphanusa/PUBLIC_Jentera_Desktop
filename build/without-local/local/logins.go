package local

import (
	"context"
	"errors"
	"io"
)

// Command is what the app would run.
type Command struct {
	Argv   []string
	Script string
	Dir    string
	Env    map[string]string
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
}

// Place is where a program keeps a login.
type Place struct{ Provider, Folder string }

// Login is what a program says about its login.
type Login struct {
	Installed                   bool
	Status, Email, Plan, Method string
}

// Here knows no logins.
type Here struct{}

var errLogins = errors.New("aplikasi ini dibangun tanpa pemeriksa login")

// Logins returns something that always fails.
func Logins(func(context.Context, Command) int) Here { return Here{} }

// Look always fails.
func (Here) Look(context.Context, []Place) (map[Place]Login, error) { return nil, errLogins }

// Login always fails.
func (Here) Login(context.Context, Place, <-chan string, func(string)) error { return errLogins }

// Logout always fails.
func (Here) Logout(context.Context, Place) error { return errLogins }
