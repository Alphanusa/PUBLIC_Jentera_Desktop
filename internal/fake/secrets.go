package fake

import (
	"sync"

	"github.com/alphanusa/public_jentera_desktop/gateway"
)

// Secrets is a keyring in memory.
type Secrets struct {
	mu   sync.Mutex
	data map[string]string
}

// Get returns a secret.
func (s *Secrets) Get(name string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.data[name]
	if !ok {
		return "", gateway.ErrNoSecret
	}
	return v, nil
}

// Set stores a secret.
func (s *Secrets) Set(name, value string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.data == nil {
		s.data = map[string]string{}
	}
	s.data[name] = value
	return nil
}

// Delete forgets a secret.
func (s *Secrets) Delete(name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.data[name]; !ok {
		return gateway.ErrNoSecret
	}
	delete(s.data, name)
	return nil
}
