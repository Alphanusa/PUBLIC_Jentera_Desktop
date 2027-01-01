package fake

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"strings"
	"sync"
)

// files are the ones of every server, by path. Those of a skill have its id in front.
type files struct {
	mu      sync.Mutex
	content map[string]string
	status  int
	code    string
	saves   bool
}

// SetFile changes a file, as somebody else on the server does.
func (j *Jentera) SetFile(path, content string) {
	j.files.mu.Lock()
	defer j.files.mu.Unlock()
	if j.files.content == nil {
		j.files.content = map[string]string{}
	}
	j.files.content[path] = content
}

// File returns what is in a file now.
func (j *Jentera) File(path string) string {
	j.files.mu.Lock()
	defer j.files.mu.Unlock()
	return j.files.content[path]
}

// FailFiles refuses to save files, until it is called with status 0. With saves the file
// changes all the same, and only the answer says that it did not.
func (j *Jentera) FailFiles(status int, code string, saves bool) {
	j.files.mu.Lock()
	defer j.files.mu.Unlock()
	j.files.status, j.files.code, j.files.saves = status, code, saves
}

func version(content string) string {
	sum := sha256.Sum256([]byte(content))
	return `"` + hex.EncodeToString(sum[:]) + `"`
}

func name(r *http.Request) string {
	path := r.URL.Query().Get("path")
	if strings.HasPrefix(r.URL.Path, "/v1/skills/") {
		return r.PathValue("id") + "/" + path
	}
	return path
}

func (f *files) read(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	content, ok := f.content[name(r)]
	if !ok {
		fail(w, 404, "file_not_found", nil)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	if len(content) <= 2<<20 {
		w.Header().Set("ETag", version(content))
	}
	_, _ = io.WriteString(w, content)
}

func (f *files) write(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(r.Body)
	f.mu.Lock()
	defer f.mu.Unlock()
	path, match := name(r), r.Header.Get("If-Match")
	if f.status != 0 && !f.saves {
		fail(w, f.status, f.code, nil)
		return
	}
	if match != "*" && match != version(f.content[path]) {
		fail(w, 409, "file_changed", nil)
		return
	}
	f.content[path] = string(raw)
	if f.status != 0 {
		fail(w, f.status, f.code, nil)
		return
	}
	w.Header().Set("ETag", version(string(raw)))
	data(w, nil)
}
