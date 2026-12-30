package shell

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Update is the newest version that was published. Version is empty when there is none.
type Update struct {
	Version string `json:"version"`
	Newer   bool   `json:"newer"`
}

var errUpdate = errors.New("Pembaruan tidak bisa dicek sekarang. Cek koneksimu, lalu coba lagi")

type release struct {
	Tag     string `json:"tag_name"`
	Address string `json:"html_url"`
}

// CheckUpdate asks for the newest version. The app does not install it by itself.
func (s *Shell) CheckUpdate(ctx context.Context) (Update, error) {
	newest, err := s.newest(ctx)
	if err != nil {
		s.o.Log.Warn("checking for an update failed", "error", err)
		return Update{}, errUpdate
	}
	version := strings.TrimPrefix(newest.Tag, "v")
	return Update{Version: version, Newer: newer(version, s.o.Version)}, nil
}

func (s *Shell) newest(ctx context.Context) (release, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, s.o.Releases, nil)
	if err != nil {
		return release{}, err
	}
	r.Header.Set("Accept", "application/vnd.github+json")
	answer, err := (&http.Client{Transport: s.transport}).Do(r)
	if err != nil {
		return release{}, err
	}
	defer func() { _ = answer.Body.Close() }()
	switch answer.StatusCode {
	case http.StatusNotFound: // Nothing was published yet.
		return release{}, nil
	case http.StatusOK:
	default:
		return release{}, errors.New(answer.Status)
	}
	var found release
	err = json.NewDecoder(http.MaxBytesReader(nil, answer.Body, 1<<20)).Decode(&found)
	return found, err
}

// openUpdate shows the page of the newest version in the browser.
func (s *Shell) openUpdate() error {
	newest, err := s.newest(context.Background())
	if err != nil || newest.Address == "" {
		return errUpdate
	}
	return s.openBrowser(newest.Address)
}

// newer compares versions such as 1.10.2. A version that is not made of numbers, as in a
// test build, is never newer and always older.
func newer(a, b string) bool {
	x, okX := numbers(a)
	y, okY := numbers(b)
	if !okX || !okY {
		return okX
	}
	for i := range x {
		if x[i] != y[i] {
			return x[i] > y[i]
		}
	}
	return false
}

func numbers(version string) (n [3]int, ok bool) {
	fields := strings.Split(version, ".")
	if len(fields) != len(n) {
		return n, false
	}
	for i, field := range fields {
		v, err := strconv.Atoi(field)
		if err != nil {
			return n, false
		}
		n[i] = v
	}
	return n, true
}
