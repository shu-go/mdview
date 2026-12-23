package workspace

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type recorder struct {
	mu   sync.Mutex
	docs []string
	list int
}

func (r *recorder) doc(p string) { r.mu.Lock(); r.docs = append(r.docs, p); r.mu.Unlock() }
func (r *recorder) lst()         { r.mu.Lock(); r.list++; r.mu.Unlock() }

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("timeout waiting for %s", what)
}

func write(t *testing.T, p, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestOpenFileReloadBaseline(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "a.md")
	write(t, p, "one")
	r := &recorder{}
	ws, err := New(r.doc, r.lst)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()

	got, err := ws.OpenFile(p)
	if err != nil || got != Canonical(p) {
		t.Fatalf("OpenFile = %q, %v", got, err)
	}
	write(t, p, "two")
	waitFor(t, "doc change", func() bool {
		c, _ := ws.Get(p)
		return string(c.Current) == "two"
	})
	c, _ := ws.Get(p)
	if string(c.Initial) != "one" || string(c.Baseline) != "one" {
		t.Errorf("initial/baseline = %q/%q", c.Initial, c.Baseline)
	}
	ws.SetBaseline(p)
	c, _ = ws.Get(p)
	if string(c.Baseline) != "two" || string(c.Initial) != "one" {
		t.Errorf("after SetBaseline: %q/%q", c.Initial, c.Baseline)
	}

	os.Remove(p)
	waitFor(t, "missing", func() bool { c, _ := ws.Get(p); return c.Missing })
	write(t, p, "three")
	waitFor(t, "recreated", func() bool { c, _ := ws.Get(p); return !c.Missing && string(c.Current) == "three" })
}

func TestFolderWatch(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "a.md"), "a")
	write(t, filepath.Join(dir, "sub", "b.markdown"), "b")
	write(t, filepath.Join(dir, "x.txt"), "x")
	write(t, filepath.Join(dir, "node_modules", "n.md"), "n")
	write(t, filepath.Join(dir, ".git", "g.md"), "g")
	r := &recorder{}
	ws, err := New(r.doc, r.lst)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	_, files, err := ws.OpenFolder(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 {
		t.Fatalf("files = %v", files)
	}
	has := func(name string) bool {
		for _, f := range ws.Snapshot().Files {
			if f.Name == name {
				return true
			}
		}
		return false
	}
	// new file in a new sub directory
	write(t, filepath.Join(dir, "new", "deep", "c.md"), "c")
	waitFor(t, "c.md added", func() bool { return has("c.md") })
	write(t, filepath.Join(dir, "new", "deep", "d.md"), "d")
	waitFor(t, "d.md added", func() bool { return has("d.md") })
	os.Remove(filepath.Join(dir, "a.md"))
	waitFor(t, "a.md removed", func() bool { return !has("a.md") })
	// writing a listed but not loaded file is reported
	sub := filepath.Join(dir, "sub", "b.markdown")
	write(t, sub, "changed")
	waitFor(t, "change notification", func() bool {
		r.mu.Lock()
		defer r.mu.Unlock()
		for _, d := range r.docs {
			if d == Canonical(sub) {
				return true
			}
		}
		return false
	})

	s := ws.Snapshot()
	if len(s.Folders) != 1 || s.Files[0].Root != Canonical(dir) {
		t.Errorf("snapshot = %+v", s)
	}
}

func TestSnapshotSorted(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "b", "z.md"), "")
	write(t, filepath.Join(dir, "a", "y.md"), "")
	write(t, filepath.Join(dir, "a", "X.md"), "")
	ws, _ := New(nil, nil)
	defer ws.Close()
	for _, p := range []string{"b/z.md", "a/y.md", "a/X.md"} {
		if _, err := ws.OpenFile(filepath.Join(dir, p)); err != nil {
			t.Fatal(err)
		}
	}
	var names []string
	for _, f := range ws.Snapshot().Files {
		names = append(names, f.Name)
	}
	if want := "X.md y.md z.md"; join(names) != want {
		t.Errorf("order = %v", names)
	}
}

func TestKindsAndText(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "a.md"), "")
	write(t, filepath.Join(dir, "b.markdown"), "")
	write(t, filepath.Join(dir, "c.mdown"), "")
	write(t, filepath.Join(dir, "d.TXT"), "\x93\xfa\x96\x7b\x8c\xea") // 日本語 in Shift_JIS
	write(t, filepath.Join(dir, "e.log"), "")
	write(t, filepath.Join(dir, "f.png"), "\x89PNG\r\n\x1a\n\x00\x00")
	write(t, filepath.Join(dir, "README"), "no extension")
	ws, _ := New(nil, nil)
	defer ws.Close()

	if _, err := ws.OpenFile(filepath.Join(dir, "f.png")); !errors.Is(err, ErrBinary) {
		t.Errorf("binary file should be refused: %v", err)
	}
	if len(ws.Snapshot().Files) != 0 {
		t.Error("a refused file must not be listed")
	}
	// a large binary is reported as binary (links fall back to the system app)
	big := filepath.Join(dir, "big.mp4")
	write(t, big, "\x00\x00\x00\x18ftypmp42"+strings.Repeat("x", MaxFileSize))
	if _, err := ReadDoc(big); !errors.Is(err, ErrBinary) {
		t.Errorf("large binary: %v", err)
	}
	large := filepath.Join(dir, "large.log")
	write(t, large, strings.Repeat("x", MaxFileSize+1))
	if _, err := ReadDoc(large); err == nil || errors.Is(err, ErrBinary) {
		t.Errorf("large text should be too large: %v", err)
	}
	for _, name := range []string{"c.mdown", "e.log", "README"} {
		if _, err := ws.OpenFile(filepath.Join(dir, name)); err != nil {
			t.Errorf("%s should open as text: %v", name, err)
		}
	}
	p, err := ws.OpenFile(filepath.Join(dir, "d.TXT"))
	if err != nil {
		t.Fatal(err)
	}
	if c, _ := ws.Get(p); string(c.Current) != "日本語" {
		t.Errorf("Shift_JIS not decoded: %q", c.Current)
	}
	if KindOf(p) != KindText || KindOf("x.Markdown") != KindMarkdown || KindOf("x.mdown") != KindText || KindOf("README") != KindText {
		t.Error("KindOf")
	}

	// folders list Markdown files only
	_, files, err := ws.OpenFolder(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range files {
		names = append(names, filepath.Base(f))
	}
	if want := "a.md b.markdown"; join(names) != want {
		t.Errorf("folder files = %v", names)
	}
}

func join(s []string) string {
	out := ""
	for i, v := range s {
		if i > 0 {
			out += " "
		}
		out += v
	}
	return out
}

func TestWikiCandidates(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "vault", "a.md"), "")
	write(t, filepath.Join(dir, "vault", "sub", "b.md"), "")
	write(t, filepath.Join(dir, "vault", "sub", "c.txt"), "")
	write(t, filepath.Join(dir, "loose", "x.md"), "")
	write(t, filepath.Join(dir, "loose", "y.md"), "")
	write(t, filepath.Join(dir, "loose", "deeper", "z.md"), "")
	ws, err := New(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	vault, _, err := ws.OpenFolder(filepath.Join(dir, "vault"))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := ws.OpenFolder(filepath.Join(vault, "sub")); err != nil { // nested: the outer folder wins
		t.Fatal(err)
	}

	got := ws.WikiCandidates(filepath.Join(vault, "sub", "b.md"))
	want := []string{filepath.Join(vault, "a.md"), filepath.Join(vault, "sub", "b.md")}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("in folder: %q, want %q", got, want)
	}

	loose := Canonical(filepath.Join(dir, "loose"))
	got = ws.WikiCandidates(filepath.Join(loose, "x.md"))
	want = []string{filepath.Join(loose, "x.md"), filepath.Join(loose, "y.md")}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("outside folders: %q, want %q", got, want)
	}
}

func TestPollRemoteFolder(t *testing.T) {
	oldCheck, oldInterval := remoteCheck, PollInterval
	remoteCheck, PollInterval = func(string) bool { return true }, 50*time.Millisecond
	defer func() { remoteCheck, PollInterval = oldCheck, oldInterval }()

	dir := t.TempDir()
	write(t, filepath.Join(dir, "a.md"), "one")
	r := &recorder{}
	ws, err := New(r.doc, r.lst)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	root, _, err := ws.OpenFolder(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ws.Get(filepath.Join(root, "a.md")); err != nil {
		t.Fatal(err)
	}
	// stop the watcher so that only polling can notice changes
	ws.mu.Lock()
	for d := range ws.watched {
		_ = ws.watcher.Remove(d)
	}
	ws.mu.Unlock()

	write(t, filepath.Join(root, "sub", "b.md"), "")
	waitFor(t, "new file listed by polling", func() bool {
		for _, f := range ws.Snapshot().Files {
			if f.Name == "b.md" {
				return true
			}
		}
		return false
	})
	time.Sleep(120 * time.Millisecond) // let the poll record a.md's stamp
	write(t, filepath.Join(root, "a.md"), "two, longer")
	waitFor(t, "document reloaded by polling", func() bool {
		c, _ := ws.Get(filepath.Join(root, "a.md"))
		return string(c.Current) == "two, longer"
	})
}

func TestIsUnder(t *testing.T) {
	sep := string(filepath.Separator)
	root := filepath.VolumeName(os.TempDir()) + sep // "C:\" on Windows, "/" elsewhere
	cases := []struct {
		path, dir string
		want      bool
	}{
		{root + "a.md", root, true}, // drive root ends with the separator
		{root + "x" + sep + "a.md", root + "x", true},
		{root + "xy" + sep + "a.md", root + "x", false},
		{root + "x", root + "x", false},
	}
	for _, c := range cases {
		if got := isUnder(c.path, c.dir); got != c.want {
			t.Errorf("isUnder(%q, %q) = %v", c.path, c.dir, got)
		}
	}
}

func TestCloseFile(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "root")
	for _, p := range []string{"root/a.md", "root/b.txt", "c.md"} {
		write(t, filepath.Join(dir, p), "x")
	}
	rec := &recorder{}
	ws, err := New(rec.doc, rec.lst)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	for _, p := range []string{"root/a.md", "root/b.txt", "c.md"} {
		if _, err := ws.OpenFile(filepath.Join(dir, p)); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := ws.OpenFolder(root); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ close, want string }{
		{"root/a.md", "c.md a.md b.txt"}, // found in the folder: stays
		{"root/b.txt", "c.md a.md"},      // in the folder, but not listed by it
		{"c.md", "a.md"},
		{"c.md", "a.md"},
	} {
		ws.CloseFile(filepath.Join(dir, c.close))
		var names []string
		for _, f := range ws.Snapshot().Files {
			names = append(names, f.Name)
		}
		if join(names) != c.want {
			t.Errorf("closed %s: files = %v, want %s", c.close, names, c.want)
		}
	}
	rec.mu.Lock()
	defer rec.mu.Unlock()
	if rec.list != 6 { // 3 files and a folder opened, 2 files dropped
		t.Errorf("list changes = %d, want 6", rec.list)
	}
}

func TestRemoveFolderWithOpenedFiles(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "root")
	sub := filepath.Join(root, "sub")
	for _, p := range []string{"root/before.md", "root/after.md", "root/after.txt", "root/sub/nested.md", "rootother/x.md"} {
		write(t, filepath.Join(dir, p), "x")
	}
	ws, err := New(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	open := func(p string) {
		t.Helper()
		if _, err := ws.OpenFile(filepath.Join(dir, p)); err != nil {
			t.Fatal(err)
		}
	}
	openFolder := func(p string) {
		t.Helper()
		if _, _, err := ws.OpenFolder(p); err != nil {
			t.Fatal(err)
		}
	}
	check := func(what, want string) {
		t.Helper()
		var names []string
		for _, f := range ws.Snapshot().Files {
			names = append(names, f.Name)
		}
		if join(names) != want {
			t.Errorf("%s: files = %v, want %s", what, names, want)
		}
	}

	open("root/before.md")
	openFolder(root)
	openFolder(sub)
	for _, p := range []string{"root/before.md", "root/after.md", "root/after.txt", "root/sub/nested.md", "rootother/x.md"} {
		open(p)
	}
	ws.Remove(root)
	check("outer folder removed", "nested.md x.md")
	ws.Remove(sub)
	check("inner folder removed", "x.md")
}
