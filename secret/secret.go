// Package secret keeps logins and keys in the secure storage of the operating system:
// Credential Manager on Windows, Keychain on macOS, and the Secret Service on Linux.
package secret

import (
	"errors"

	"github.com/zalando/go-keyring"

	"github.com/alphanusa/public_jentera_desktop/gateway"
)

// Keyring stores under one name, which the user can find in the system's own app.
type Keyring struct{ Service string }

// Get returns gateway.ErrNoSecret when nothing is stored.
func (k Keyring) Get(name string) (string, error) {
	value, err := keyring.Get(k.Service, name)
	return value, translate(err)
}

// Set stores a value, over an earlier one.
func (k Keyring) Set(name, value string) error {
	return keyring.Set(k.Service, name, value)
}

// Delete returns gateway.ErrNoSecret when nothing is stored.
func (k Keyring) Delete(name string) error {
	return translate(keyring.Delete(k.Service, name))
}

func translate(err error) error {
	if errors.Is(err, keyring.ErrNotFound) {
		return gateway.ErrNoSecret
	}
	return err
}
