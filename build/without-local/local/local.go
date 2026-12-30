// Package local takes the place of the backend's package of the same name in builds by
// whoever can not read that repository, such as CI (WITHOUT_LOCAL=1 in scripts/build).
// The app then shows why the Local workspace does not open, and everything else works.
package local

import (
	"errors"
	"io/fs"
	"net/http"
)

// Options is what the app passes.
type Options struct {
	Dir, Key, Name, User string
	Agent                fs.FS
}

// Jentera never exists.
type Jentera struct{ http.RoundTripper }

// Start always fails.
func Start(Options) (*Jentera, error) {
	return nil, errors.New("aplikasi ini dibangun tanpa workspace Lokal")
}

// Close is never called.
func (*Jentera) Close() error { return nil }
