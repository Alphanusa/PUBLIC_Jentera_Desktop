package gateway

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
)

// Editing lets files of the workspace's servers be edited with a program on this computer.
// Each gets a copy here that goes back to its server whenever the program saves it, until
// the user is done with it or the app ends.
type Editing struct {
	// Dir holds the copies. What the servers have too is deleted when the app ends.
	Dir string
	// Editor is the name of the program, for the screens, or "" when there is none.
	Editor func() string
	// Open shows a copy in it.
	Open func(file string) error
	// Stuck hears of a change that did not reach the server, once until one does.
	Stuck func(Edit)
}

// Edit is a file of a server or a skill that is open in an editor on this computer.
type Edit struct {
	ID string `json:"id"`
	// Server is the id of the server, or SkillPrefix and the id of a skill.
	Server string `json:"server"`
	Path   string `json:"path"`
	State  string `json:"state"`
	// Code and Error say why the last change is not on the server.
	Code    string     `json:"code"`
	Error   string     `json:"error"`
	SavedAt *time.Time `json:"saved_at"`
}

// SkillPrefix marks a file that Jentera keeps itself, as part of a skill for AIs.
const SkillPrefix = "skill:"

// States of an Edit.
const (
	editOpen     = "open" // nothing to save yet
	editSaving   = "saving"
	editSaved    = "saved"
	editRetrying = "retrying"
	editChanged  = "changed" // somebody else changed the file on the server
	editFailed   = "failed"
)

const (
	// editLimit is what Jentera saves in one piece.
	editLimit = 2 << 20
	// editPause is how long a copy must stay the same before it is sent: editors empty a
	// file before they fill it again.
	editPause   = 500 * time.Millisecond
	editRetry   = 5 * time.Second
	editTimeout = 2 * time.Minute
)

type edits struct {
	Editing
	g       *Gateway
	opening sync.Mutex

	mu  sync.Mutex
	all []*edit // in the order in which they were opened
}

// edit is one copy. What its embedded Edit says is guarded by edits.mu, the rest by work.
type edit struct {
	Edit
	file string
	// ctx ends when the user is done with the file, or with the gateway.
	ctx    context.Context
	cancel context.CancelFunc

	work    sync.Mutex
	base    editBase
	tried   stamp // the copy as it was when it was last looked at
	pause   time.Duration
	retryAt time.Time
	told    bool
	// lost is the sum of a change that may have arrived, although no answer said so.
	lost string
}

// editBase is what a copy was made from. It is stored next to the copy, so that a change
// that did not reach the server survives the end of the app.
type editBase struct {
	Server  string `json:"server"`
	Path    string `json:"path"`
	Name    string `json:"name"`
	Version string `json:"version"`
	Sum     string `json:"sum"`
}

// stamp changes with every save.
type stamp struct{ size, at int64 }

func stampOf(file string) (stamp, error) {
	info, err := os.Stat(file)
	if err != nil {
		return stamp{}, err
	}
	return stamp{info.Size(), info.ModTime().UnixNano()}, nil
}

func sumOf(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// unsent reports whether the copy has something that the server does not, also when that
// can not be told because an editor holds the copy. With one.work held.
func (one *edit) unsent() bool {
	data, err := os.ReadFile(one.file)
	if err != nil {
		return !errors.Is(err, fs.ErrNotExist)
	}
	return sumOf(data) != one.base.Sum
}

var (
	errEditGone   = errors.New("File itu tidak lagi terbuka di editor")
	errEditEditor = errors.New("Editor tidak bisa dibuka. Pilih editor lain di Pengaturan aplikasi")
	errEditCopy   = errors.New("Salinan file tidak bisa dibuat di komputer ini")
	errEditBig    = &Refusal{Status: http.StatusRequestEntityTooLarge, Code: "file_too_large", Message: "Paling besar 2 MB untuk diedit. Unduh file ini, lalu unggah lagi setelah diubah"}
	errEditBinary = &Refusal{Status: http.StatusConflict, Code: "not_text", Message: "Ini bukan file teks. Unduh untuk membukanya"}
	errEditEmpty  = &Refusal{Code: "emptied", Message: "Isi file jadi kosong. Simpan kalau memang itu maksudmu"}
	errEditUnsent = &Refusal{Status: http.StatusConflict, Code: "unsent", Message: "Perubahan terakhir belum tersimpan ke server"}
)

// restore takes in what the app left behind: changes that did not reach the server are sent
// now, and everything else is deleted.
func (e *edits) restore() {
	entries, err := os.ReadDir(e.Dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		e.g.o.Log.Error("reading the copies of files failed", "workspace", e.g.o.ID, "error", err)
	}
	for _, entry := range entries {
		id := entry.Name()
		if !entry.IsDir() {
			if strings.HasSuffix(id, unfinished) {
				_ = os.Remove(filepath.Join(e.Dir, id))
			}
			continue
		}
		var base editBase
		raw, err := os.ReadFile(e.baseOf(id))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			e.g.o.Log.Error("reading the copy of a file failed", "workspace", e.g.o.ID, "error", err)
			continue
		}
		if json.Unmarshal(raw, &base) != nil {
			e.erase(id)
			continue
		}
		one := e.make(id, base)
		if !one.unsent() {
			e.erase(id)
			continue
		}
		one.State, one.Error = editRetrying, "Belum sempat tersimpan ke server"
		e.all = append(e.all, one)
		go e.follow(one)
	}
}

func (e *edits) make(id string, base editBase) *edit {
	one := &edit{
		Edit: Edit{ID: id, Server: base.Server, Path: base.Path, State: editOpen},
		base: base, file: filepath.Join(e.Dir, id, filepath.Base(base.Name)),
	}
	one.ctx, one.cancel = context.WithCancel(e.g.ctx)
	return one
}

// close deletes the copies whose content is on the server. The gateway's context has ended.
func (e *edits) close() {
	for _, one := range e.list() {
		one.work.Lock()
		if !one.unsent() {
			e.erase(one.ID)
		}
		one.work.Unlock()
	}
}

func (e *edits) baseOf(id string) string { return filepath.Join(e.Dir, id+".json") }

func (e *edits) erase(id string) {
	// Without the first, restore deletes the second.
	if err := errors.Join(os.RemoveAll(e.baseOf(id)), os.RemoveAll(filepath.Join(e.Dir, id))); err != nil {
		e.g.o.Log.Error("deleting the copy of a file failed", "workspace", e.g.o.ID, "error", err)
	}
}

func (e *edits) list() []*edit {
	e.mu.Lock()
	defer e.mu.Unlock()
	return slices.Clone(e.all)
}

func (e *edits) find(same func(*edit) bool) *edit {
	all := e.list()
	if i := slices.IndexFunc(all, same); i >= 0 {
		return all[i]
	}
	return nil
}

// set changes what the screens show about a file.
func (e *edits) set(one *edit, change func(*Edit)) {
	e.mu.Lock()
	change(&one.Edit)
	e.mu.Unlock()
}

// open makes a copy of a file and shows it in the editor, or shows the copy that is open.
func (e *edits) open(ctx context.Context, server, p string) error {
	e.opening.Lock()
	defer e.opening.Unlock()
	if one := e.find(func(o *edit) bool { return o.Server == server && o.Path == p }); one != nil {
		one.work.Lock()
		defer one.work.Unlock()
		if one.unsent() {
			return e.show(one)
		}
		return e.pull(ctx, one, false)
	}
	data, version, err := e.g.readFile(ctx, server, p)
	if err != nil {
		return err
	}
	if !isText(data) {
		return errEditBinary
	}
	// In lower case, because Windows does not tell the difference.
	one := e.make(strings.ToLower(rand.Text()), editBase{Server: server, Path: p, Name: localName(p)})
	if err := os.MkdirAll(filepath.Dir(one.file), 0o700); err != nil {
		e.g.o.Log.Error("making a folder for a file failed", "workspace", e.g.o.ID, "error", err)
		return errEditCopy
	}
	if err = e.fill(one, data, version); err == nil {
		err = e.show(one)
	}
	if err != nil {
		e.erase(one.ID)
		return err
	}
	e.mu.Lock()
	e.all = append(e.all, one)
	e.mu.Unlock()
	go e.follow(one)
	e.g.o.Changed()
	return nil
}

func (e *edits) show(one *edit) error {
	if err := e.Open(one.file); err != nil {
		e.g.o.Log.Error("opening the editor failed", "error", err)
		return errEditEditor
	}
	return nil
}

// pull replaces the copy with what the server has, and shows it again because not every
// editor notices. A change in the copy only gets lost with discard. With one.work held.
func (e *edits) pull(ctx context.Context, one *edit, discard bool) error {
	data, version, err := e.g.readFile(ctx, one.base.Server, one.base.Path)
	if err != nil {
		return err
	}
	if !discard && one.unsent() { // saved while the server answered
		return e.show(one)
	}
	if version != one.base.Version || one.unsent() {
		if err := e.fill(one, data, version); err != nil {
			return err
		}
	}
	one.told, one.pause, one.lost = false, 0, ""
	e.set(one, func(v *Edit) { v.State, v.Code, v.Error = editOpen, "", "" })
	return e.show(one)
}

// fill writes the copy, and what it was made from. When it fails, the copy is still the old
// one: half of the new one would look like a change of the user.
func (e *edits) fill(one *edit, data []byte, version string) error {
	err := e.replace(one.file, data)
	if err == nil {
		one.tried, _ = stampOf(one.file)
		err = e.remember(one, data, version)
	}
	if err != nil {
		e.g.o.Log.Error("copying a file failed", "workspace", e.g.o.ID, "error", err)
		return errEditCopy
	}
	return nil
}

func (e *edits) remember(one *edit, data []byte, version string) error {
	one.base.Version, one.base.Sum = version, sumOf(data)
	raw, err := json.Marshal(one.base)
	if err != nil {
		return err
	}
	return e.replace(e.baseOf(one.ID), raw)
}

// unfinished ends the name of a file that is still being written.
const unfinished = ".baru"

func (e *edits) replace(file string, data []byte) error {
	temporary := filepath.Join(e.Dir, rand.Text()+unfinished)
	err := os.WriteFile(temporary, data, 0o600)
	if err == nil {
		err = os.Rename(temporary, file)
	}
	if err != nil {
		_ = os.Remove(temporary)
	}
	return err
}

// follow sends the copy after every save, until the user is done with it.
func (e *edits) follow(one *edit) {
	tick := time.NewTicker(editPause)
	defer tick.Stop()
	var last stamp
	for {
		select {
		case <-one.ctx.Done():
			return
		case <-tick.C:
		}
		// Missing for a moment while an editor replaces it.
		now, err := stampOf(one.file)
		if err != nil || now != last {
			last = now
			continue
		}
		one.work.Lock()
		if again := !one.retryAt.IsZero() && time.Now().After(one.retryAt); again || now != one.tried {
			e.send(one, one.base.Version, false)
		}
		one.work.Unlock()
	}
}

// send saves the copy on the server, where match is the version that it replaces. sure says
// that the user wants this content, even when it is empty. With one.work held.
func (e *edits) send(one *edit, match string, sure bool) {
	before, err := stampOf(one.file)
	if err != nil {
		return
	}
	var data []byte
	if before.size <= editLimit {
		if data, err = os.ReadFile(one.file); err != nil {
			return // The editor holds it. The next look succeeds.
		}
		if after, err := stampOf(one.file); err != nil || after != before {
			return
		}
	}
	one.tried, one.retryAt = before, time.Time{}
	sum := sumOf(data)
	switch {
	case before.size > editLimit:
		e.fail(one, errEditBig)
		return
	case !sure && sum == one.base.Sum:
		e.settle(one, false)
		return
	case !sure && len(data) == 0:
		// A full disk leaves an empty file too.
		e.fail(one, errEditEmpty)
		return
	}
	e.set(one, func(v *Edit) { v.State = editSaving })
	version, err := e.g.writeFile(one.ctx, one.base.Server, one.base.Path, match, data)
	var refused *Refusal
	if errors.As(err, &refused) && refused.Code == "file_changed" {
		// Maybe by the user, when only the answer to that got lost.
		if there, v, failed := e.g.readFile(one.ctx, one.base.Server, one.base.Path); failed == nil {
			switch sumOf(there) {
			case sum:
				version, err = v, nil
			case one.lost:
				version, err = e.g.writeFile(one.ctx, one.base.Server, one.base.Path, v, data)
			}
		}
	}
	if err != nil {
		if one.ctx.Err() == nil {
			if e.fail(one, err); !one.retryAt.IsZero() {
				one.lost = sum
			}
		}
		return
	}
	if err := e.remember(one, data, version); err != nil {
		e.g.o.Log.Error("remembering a saved file failed", "workspace", e.g.o.ID, "error", err)
	}
	e.settle(one, true)
}

// settle says that the server has what the copy has.
func (e *edits) settle(one *edit, saved bool) {
	one.told, one.pause, one.lost = false, 0, ""
	e.set(one, func(v *Edit) {
		if saved {
			now := time.Now()
			v.SavedAt = &now
		}
		v.State, v.Code, v.Error = editOpen, "", ""
		if v.SavedAt != nil {
			v.State = editSaved
		}
	})
}

func (e *edits) fail(one *edit, err error) {
	state, code, text := editRetrying, "", ErrUnreachable.Error()
	var refused *Refusal
	if errors.As(err, &refused) {
		code, text = refused.Code, refused.Message
		switch {
		case code == "file_changed":
			state = editChanged
		case refused.Status == http.StatusUnauthorized:
			text = "Login di workspace ini sudah berakhir. Login lagi supaya tersimpan"
		case refused.Status >= http.StatusInternalServerError, refused.Status == http.StatusTooManyRequests, code == "server_not_connected":
		default:
			state = editFailed
		}
	}
	first := one.pause == 0
	if state == editRetrying {
		one.pause = min(max(editRetry, one.pause*2), time.Minute)
		one.retryAt = time.Now().Add(one.pause)
	}
	e.g.o.Log.Warn("saving a file on its server failed", "workspace", e.g.o.ID, "code", code, "error", err)
	e.set(one, func(v *Edit) { v.State, v.Code, v.Error = state, code, text })
	if one.told || state == editRetrying && first {
		return // The next attempt may well succeed.
	}
	one.told = true
	e.mu.Lock()
	told := one.Edit
	e.mu.Unlock()
	e.Stuck(told)
}

// finish deletes the copy. Without discard it first sends what is new, and keeps the copy
// when that fails.
func (e *edits) finish(one *edit, discard bool) error {
	if discard {
		one.cancel()
	}
	one.work.Lock()
	defer one.work.Unlock()
	if !discard && one.unsent() {
		if e.send(one, one.base.Version, false); one.unsent() {
			return errEditUnsent
		}
	}
	one.cancel()
	e.mu.Lock()
	e.all = slices.DeleteFunc(e.all, func(o *edit) bool { return o == one })
	e.mu.Unlock()
	e.erase(one.ID)
	e.g.o.Changed()
	return nil
}

// serve answers the screens. Every answer has all files.
func (e *edits) serve(w http.ResponseWriter, r *http.Request, id string) {
	var in struct{ Server, Path, Action string }
	if r.Method == http.MethodPost && json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&in) != nil {
		WriteError(w, http.StatusBadRequest, "bad_request", "Isian tidak valid")
		return
	}
	one := e.find(func(o *edit) bool { return o.ID == id })
	var err error
	switch {
	case r.Method == http.MethodGet && id == "":
	case r.Method == http.MethodPost && id == "":
		err = e.open(r.Context(), in.Server, in.Path)
	case one == nil:
		err = errEditGone
	case r.Method == http.MethodDelete:
		err = e.finish(one, r.URL.Query().Has("discard"))
	case r.Method == http.MethodPost:
		err = e.act(r.Context(), one, in.Action)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var refused *Refusal
	switch {
	case errors.As(err, &refused):
		WriteError(w, refused.Status, refused.Code, refused.Message)
	case errors.Is(err, errEditGone), errors.Is(err, errEditEditor), errors.Is(err, errEditCopy):
		WriteError(w, http.StatusConflict, "edit_failed", err.Error())
	case err != nil:
		WriteError(w, http.StatusBadGateway, "unreachable", ErrUnreachable.Error())
	default:
		list := []Edit{}
		e.mu.Lock()
		for _, one := range e.all {
			list = append(list, one.Edit)
		}
		e.mu.Unlock()
		WriteJSON(w, http.StatusOK, map[string]any{"editor": e.Editor(), "edits": list})
	}
}

func (e *edits) act(ctx context.Context, one *edit, action string) error {
	one.work.Lock()
	defer one.work.Unlock()
	switch action {
	case "save":
		e.send(one, one.base.Version, true)
	case "overwrite":
		e.send(one, "*", true)
	case "reload":
		return e.pull(ctx, one, true)
	default:
		return &Refusal{Status: http.StatusBadRequest, Code: "bad_request", Message: "Tindakan itu tidak dikenal"}
	}
	return nil
}

// isText tells text from other content. A zero byte is only in text when that is UTF-16,
// which says so with its first two bytes.
func isText(data []byte) bool {
	return !bytes.Contains(data, []byte{0}) || bytes.HasPrefix(data, []byte{0xff, 0xfe}) || bytes.HasPrefix(data, []byte{0xfe, 0xff})
}

// device are names that mean something else than a file on Windows.
var device = regexp.MustCompile(`(?i)^(con|prn|aux|nul|com\d|lpt\d) *(\.|$)`)

// localName is the name of a file as every system can have it. Editors choose the language
// by its end, so that stays.
func localName(p string) string {
	name := []rune(strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) || strings.ContainsRune(`<>:"/\|?*`, r) {
			return '_'
		}
		return r
	}, path.Base(p)))
	// Together at most 255 bytes, which is the limit of Linux.
	text := strings.TrimRight(string(name[max(0, len(name)-60):]), ". ")
	switch {
	case text == "":
		return "_"
	case device.MatchString(text):
		return "_" + text
	case strings.HasSuffix(strings.ToLower(text), ".code-workspace"):
		return text + ".json" // VS Code would open the folders in it instead.
	}
	return text
}

// readFile returns a file of a server that is small enough to be saved again.
func (g *Gateway) readFile(ctx context.Context, server, p string) (data []byte, version string, err error) {
	ctx, cancel := context.WithTimeout(ctx, editTimeout)
	defer cancel()
	answer, err := g.file(ctx, http.MethodGet, server, p, "", nil)
	if err != nil {
		return nil, "", err
	}
	defer func() { _ = answer.Body.Close() }()
	// Only a file that can be saved again has a version.
	if version = answer.Header.Get("ETag"); version == "" || answer.ContentLength > editLimit {
		return nil, "", errEditBig
	}
	data, err = io.ReadAll(io.LimitReader(answer.Body, editLimit+1))
	if err == nil && len(data) > editLimit {
		err = errEditBig
	}
	return data, version, err
}

// writeFile replaces a version of a file, and returns the new one.
func (g *Gateway) writeFile(ctx context.Context, server, p, match string, data []byte) (version string, err error) {
	ctx, cancel := context.WithTimeout(ctx, editTimeout)
	defer cancel()
	answer, err := g.file(ctx, http.MethodPut, server, p, match, data)
	if err != nil {
		return "", err
	}
	_ = answer.Body.Close()
	return answer.Header.Get("ETag"), nil
}

func (g *Gateway) file(ctx context.Context, method, server, p, match string, data []byte) (*http.Response, error) {
	owner := "/v1/servers"
	if id, ok := strings.CutPrefix(server, SkillPrefix); ok {
		owner, server = "/v1/skills", id
	}
	target := g.upstream.JoinPath(owner, url.PathEscape(server), "files/content")
	target.RawQuery = url.Values{"path": {p}}.Encode()
	r, err := http.NewRequestWithContext(ctx, method, target.String(), bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	r.Header.Set("Content-Type", "application/octet-stream")
	if match != "" {
		r.Header.Set("If-Match", match)
	}
	if token := g.currentToken(); token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	answer, err := g.client.Do(r)
	if err != nil || answer.StatusCode == http.StatusOK {
		return answer, err
	}
	defer func() { _ = answer.Body.Close() }()
	raw, _ := io.ReadAll(io.LimitReader(answer.Body, jsonLimit))
	refused := refusal(answer.StatusCode, raw)
	if refused.Message == "" { // from something in front of Jentera
		refused.Status = max(refused.Status, http.StatusBadGateway)
		refused.Message = fmt.Sprintf("Jentera menjawab dengan error %d", answer.StatusCode)
	}
	return nil, refused
}
