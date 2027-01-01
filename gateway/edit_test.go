package gateway_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/alphanusa/public_jentera_desktop/gateway"
)

// desk is someone with an editor. The world's gateway opens files in it.
type desk struct {
	*world
	dir    string
	opened []string
	stuck  []string
	broken bool
}

func newDesk(t *testing.T) *desk {
	d := &desk{dir: t.TempDir()}
	d.world = startWith(t, func(o *gateway.Options) {
		o.Editing = gateway.Editing{
			Dir: d.dir, Editor: func() string { return "Editor Uji" },
			Open: func(file string) error {
				if d.broken {
					return errors.New("no such program")
				}
				d.opened = append(d.opened, file)
				return nil
			},
			Stuck: func(e gateway.Edit) {
				d.mu.Lock()
				defer d.mu.Unlock()
				d.stuck = append(d.stuck, e.Path+" "+e.State)
			},
		}
	})
	d.signIn()
	return d
}

func (d *desk) ask(method, path, body string) (list []gateway.Edit, code string) {
	d.Helper()
	r := d.do(method, "/_desktop/edits"+path, body)
	var answer struct {
		Editor, Error, Message string
		Edits                  []gateway.Edit
	}
	if err := json.Unmarshal([]byte(read(r)), &answer); err != nil {
		d.Fatal(err)
	}
	if (r.StatusCode == http.StatusOK) != (answer.Editor == "Editor Uji") || (answer.Error != "") != (answer.Message != "") {
		d.Errorf("%d %+v", r.StatusCode, answer)
	}
	return answer.Edits, answer.Error
}

// edit opens a file and returns its copy.
func (d *desk) edit(path string) (id, file string) {
	d.Helper()
	list, code := d.ask("POST", "", `{"server":"s1","path":"`+path+`"}`)
	if code != "" {
		d.Fatal(code)
	}
	return list[len(list)-1].ID, d.opened[len(d.opened)-1]
}

func (d *desk) save(file, text string) {
	d.Helper()
	if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
		d.Fatal(err)
	}
}

func (d *desk) state(want string) gateway.Edit {
	d.Helper()
	var list []gateway.Edit
	for range 200 {
		if list, _ = d.ask("GET", "", ""); len(list) == 1 && list[0].State == want {
			return list[0]
		}
		time.Sleep(25 * time.Millisecond)
	}
	d.Fatalf("not %q: %+v", want, list)
	return gateway.Edit{}
}

// told is what the user got notifications about.
func (d *desk) told() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return strings.Join(d.stuck, ", ")
}

func (d *desk) onServer(path, want string) {
	d.Helper()
	if got := d.jentera.File(path); got != want {
		d.Errorf("%s has %q on the server, want %q", path, got, want)
	}
}

func (d *desk) left() (names []string) {
	_ = filepath.WalkDir(d.dir, func(p string, _ os.DirEntry, _ error) error {
		if p != d.dir {
			names = append(names, p)
		}
		return nil
	})
	return names
}

func TestEdit(t *testing.T) {
	t.Parallel()
	d := newDesk(t)
	d.jentera.SetFile("/srv/app/.env", "A=1\r\nB=\xe9\r\n")
	id, file := d.edit("/srv/app/.env")
	if got, _ := os.ReadFile(file); string(got) != "A=1\r\nB=\xe9\r\n" || filepath.Base(file) != ".env" {
		t.Errorf("%s: %q", file, got)
	}
	if info, err := os.Stat(file); err != nil || os.PathSeparator == '/' && info.Mode().Perm() != 0o600 {
		t.Error(info, err)
	}
	if d.gate.State().Editing != 1 {
		t.Error("the bar does not know of the file")
	}

	d.save(file, "A=2\r\nB=\xe9\r\n")
	if e := d.state("saved"); e.SavedAt == nil || e.Error != "" {
		t.Errorf("%+v", e)
	}
	d.onServer("/srv/app/.env", "A=2\r\nB=\xe9\r\n")

	// As editors do that write a new file and put it in the place of the old one.
	d.save(file+"~", "A=3\r\n")
	if err := os.Rename(file+"~", file); err != nil {
		t.Fatal(err)
	}
	for range 200 {
		if d.jentera.File("/srv/app/.env") == "A=3\r\n" {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	d.onServer("/srv/app/.env", "A=3\r\n")

	// Again the same copy, with what is new on the server.
	d.jentera.SetFile("/srv/app/.env", "A=4\r\n")
	if again, same := d.edit("/srv/app/.env"); again != id || same != file {
		t.Errorf("another copy: %s", same)
	}
	if got, _ := os.ReadFile(file); string(got) != "A=4\r\n" {
		t.Errorf("%q", got)
	}

	// The last save counts, also right before the user is done.
	d.save(file, "A=5\r\n")
	if list, code := d.ask("DELETE", "/"+id, ""); code != "" || len(list) != 0 {
		t.Error(list, code)
	}
	d.onServer("/srv/app/.env", "A=5\r\n")
	if left := d.left(); left != nil {
		t.Errorf("left behind: %q", left)
	}
	if _, code := d.ask("POST", "/"+id, `{"action":"save"}`); code != "edit_failed" {
		t.Error(code)
	}
}

func TestEditSkill(t *testing.T) {
	t.Parallel()
	d := newDesk(t)
	d.jentera.SetFile("k1/SKILL.md", "Uji dulu.")
	list, code := d.ask("POST", "", `{"server":"skill:k1","path":"SKILL.md"}`)
	if code != "" || len(list) != 1 || list[0].Server != "skill:k1" || filepath.Base(d.opened[0]) != "SKILL.md" {
		t.Fatal(list, code, d.opened)
	}
	d.save(d.opened[0], "Uji dulu, baru selesai.")
	d.state("saved")
	d.onServer("k1/SKILL.md", "Uji dulu, baru selesai.")
}

func TestEditConflict(t *testing.T) {
	t.Parallel()
	d := newDesk(t)
	d.jentera.SetFile("/srv/a.txt", "satu")
	id, file := d.edit("/srv/a.txt")
	d.jentera.SetFile("/srv/a.txt", "dari AI")
	d.save(file, "dariku")
	if e := d.state("changed"); e.Code != "file_changed" {
		t.Errorf("%+v", e)
	}
	d.save(file, "dariku lagi")
	time.Sleep(1500 * time.Millisecond)
	d.state("changed")
	d.onServer("/srv/a.txt", "dari AI")
	if told := d.told(); told != "/srv/a.txt changed" {
		t.Errorf("told of %q", told)
	}
	if _, code := d.ask("DELETE", "/"+id, ""); code != "unsent" {
		t.Error(code)
	}

	if _, code := d.ask("POST", "/"+id, `{"action":"overwrite"}`); code != "" {
		t.Error(code)
	}
	d.state("saved")
	d.onServer("/srv/a.txt", "dariku lagi")

	d.jentera.SetFile("/srv/a.txt", "dari AI lagi")
	d.save(file, "dariku lagi dan lagi")
	d.state("changed")
	if list, code := d.ask("POST", "/"+id, `{"action":"reload"}`); code != "" || list[0].State != "open" {
		t.Error(list, code)
	}
	if got, _ := os.ReadFile(file); string(got) != "dari AI lagi" || len(d.opened) != 2 {
		t.Errorf("%q %q", got, d.opened)
	}
	time.Sleep(1200 * time.Millisecond)
	d.onServer("/srv/a.txt", "dari AI lagi")

	d.jentera.SetFile("/srv/a.txt", "x")
	d.save(file, "dibuang")
	d.state("changed")
	if list, code := d.ask("DELETE", "/"+id+"?discard", ""); code != "" || len(list) != 0 || d.left() != nil {
		t.Error(list, code, d.left())
	}
	d.onServer("/srv/a.txt", "x")
}

func TestEditThatDoesNotArrive(t *testing.T) {
	t.Parallel()
	d := newDesk(t)
	d.jentera.SetFile("/srv/a.txt", "satu")
	id, file := d.edit("/srv/a.txt")

	// The change arrived, but the answer to it did not.
	d.jentera.FailFiles(http.StatusBadGateway, "file_failed", true)
	d.save(file, "dua")
	d.state("retrying")
	d.onServer("/srv/a.txt", "dua")
	if told := d.told(); told != "" {
		t.Errorf("told of %q before it tried again", told)
	}
	d.jentera.FailFiles(0, "", false)
	if d.ask("POST", "/"+id, `{"action":"save"}`); d.state("saved").Error != "" {
		t.Error("still an error")
	}
	// The same, but the user goes on before the next attempt.
	d.jentera.FailFiles(http.StatusBadGateway, "file_failed", true)
	d.save(file, "dua lagi")
	d.state("retrying")
	d.jentera.FailFiles(0, "", false)
	d.save(file, "dua lagi, lalu lagi")
	d.state("saved")
	d.onServer("/srv/a.txt", "dua lagi, lalu lagi")

	// A file of root.
	d.jentera.FailFiles(http.StatusConflict, "file_permission_denied", false)
	d.save(file, "tiga")
	if e := d.state("failed"); e.Code != "file_permission_denied" || e.Error == "" {
		t.Errorf("%+v", e)
	}
	d.jentera.FailFiles(0, "", false)

	// A full disk empties files.
	d.save(file, "")
	for e := d.state("failed"); e.Code != "emptied"; e = d.state("failed") {
		time.Sleep(100 * time.Millisecond)
	}
	d.onServer("/srv/a.txt", "dua lagi, lalu lagi")
	d.ask("POST", "/"+id, `{"action":"save"}`)
	d.state("saved")
	d.onServer("/srv/a.txt", "")

	d.save(file, strings.Repeat("x", 2<<20+1))
	if e := d.state("failed"); e.Code != "file_too_large" {
		t.Errorf("%+v", e)
	}
}

func TestEditsAfterTheAppEnds(t *testing.T) {
	t.Parallel()
	d := newDesk(t)
	d.jentera.SetFile("/srv/a.txt", "satu")
	d.jentera.SetFile("/srv/b.txt", "satu")
	_, a := d.edit("/srv/a.txt")
	d.edit("/srv/b.txt")
	d.jentera.FailFiles(http.StatusBadGateway, "server_not_connected", false)
	d.save(a, "dua")
	d.gate.Close()
	if left := strings.Join(d.left(), " "); !strings.Contains(left, "a.txt") || strings.Contains(left, "b.txt") {
		t.Errorf("left behind: %s", left)
	}
	d.save(filepath.Join(d.dir, "x.baru"), "setengah")
	if err := os.MkdirAll(filepath.Join(d.dir, "yatim"), 0o700); err != nil {
		t.Fatal(err)
	}
	d.jentera.FailFiles(0, "", false)
	d.begin()
	if e := d.state("saved"); e.Path != "/srv/a.txt" || e.Server != "s1" {
		t.Errorf("%+v", e)
	}
	d.onServer("/srv/a.txt", "dua")
	d.gate.Close()
	if left := d.left(); left != nil {
		t.Errorf("left behind: %q", left)
	}
}

func TestEditRefuses(t *testing.T) {
	t.Parallel()
	d := newDesk(t)
	d.jentera.SetFile("/srv/program", "\x7fELF\x00")
	d.jentera.SetFile("/srv/besar.log", strings.Repeat("x", 2<<20+1))
	d.jentera.SetFile("/srv/a.txt", "satu")
	for path, want := range map[string]string{"/srv/program": "not_text", "/srv/besar.log": "file_too_large", "/srv/hilang": "file_not_found"} {
		if _, code := d.ask("POST", "", `{"server":"s1","path":"`+path+`"}`); code != want {
			t.Errorf("%s: %q, want %q", path, code, want)
		}
	}
	d.broken = true
	if _, code := d.ask("POST", "", `{"server":"s1","path":"/srv/a.txt"}`); code != "edit_failed" {
		t.Error(code)
	}
	if d.opened != nil || d.left() != nil {
		t.Errorf("opened %q, left %q", d.opened, d.left())
	}
	d.broken = false

	// UTF-16 is text, although it has zero bytes.
	d.jentera.SetFile("/srv/utf16.reg", "\xff\xfea\x00")
	d.edit("/srv/utf16.reg")
	for path, want := range map[string]string{
		`/srv/CON.txt`: "_CON.txt", `/srv/a:b?.sh`: "a_b_.sh", `/srv/akhir. `: "akhir", `/srv/x.code-workspace`: "x.code-workspace.json",
		"/srv/" + strings.Repeat("é", 100) + ".yaml": strings.Repeat("é", 55) + ".yaml",
	} {
		d.jentera.SetFile(path, "x")
		if _, file := d.edit(path); filepath.Base(file) != want {
			t.Errorf("%s became %s", path, filepath.Base(file))
		}
	}
}
