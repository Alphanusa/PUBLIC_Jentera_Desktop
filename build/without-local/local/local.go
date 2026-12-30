// Package local takes the place of the backend's package of the same name in builds by
// whoever can not read that repository, such as CI (WITHOUT_LOCAL=1 in scripts/build).
// The app then shows why the Local workspace does not open, and everything else works.
package local

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"net/http"
)

// Options is what the app passes.
type Options struct {
	Dir, Key, Name, User, AppCommand string
	Agent                            fs.FS
	Asked                            func(path string)
	Notify                           func(title, body, path string)
}

// Jentera never exists.
type Jentera struct{ http.RoundTripper }

// Start always fails.
func Start(Options) (*Jentera, error) {
	return nil, errors.New("aplikasi ini dibangun tanpa workspace Lokal")
}

// ServeApp is never called.
func (*Jentera) ServeApp(context.Context, io.ReadWriteCloser) error { return nil }

// Close is never called.
func (*Jentera) Close() error { return nil }
