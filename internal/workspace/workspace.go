// Package workspace manages the documents and folders opened in mdview,
// shared by all windows: file contents (initial / baseline / current), the
// file list shown in the sidebar, and file system watching.
package workspace

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"

	"github.com/shu-go/mdview/internal/safepath"
	"github.com/shu-go/mdview/internal/textenc"
)

// Debounce is the delay between a file system event and its handling.
var Debounce = 120 * time.Millisecond

// File kinds (how a document is rendered), decided by the file extension:
// .md / .markdown are Markdown, any other file is shown as plain text.
const (
	KindMarkdown = "markdown"
	KindText     = "text"
)

// MarkdownExts are the Markdown file extensions.
var MarkdownExts = []string{".md", ".markdown"}

// MaxFileSize limits the size of a document.
const MaxFileSize = 32 << 20

// KindOf returns the kind of path.
func KindOf(path string) string {
	if IsMarkdown(path) {
		return KindMarkdown
	}
	return KindText
}

// IsMarkdown reports whether path has a Markdown file extension.
func IsMarkdown(path string) bool {
	return slices.Contains(MarkdownExts, strings.ToLower(filepath.Ext(path)))
}

// ErrBinary is returned for files that are not text (NUL bytes).
var ErrBinary = errors.New("not a text file")

// ReadDoc reads a document as UTF-8 text (size limit, binary check, encoding detection).
// The binary check comes first, so that a large binary file is reported as
// binary (ErrBinary), not as too large.
func ReadDoc(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	head := make([]byte, textenc.BinaryCheckSize)
	n, err := io.ReadFull(f, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return nil, err
	}
	if textenc.IsBinary(head[:n]) {
		return nil, fmt.Errorf("%w: %s", ErrBinary, path)
	}
	if st.Size() > MaxFileSize {
		return nil, fmt.Errorf("file too large (over %d MB): %s", MaxFileSize>>20, path)
	}
	rest, err := io.ReadAll(f)
	if err != nil {
		return nil, err
	}
	return textenc.Decode(append(head[:n], rest...)), nil
}

// skipDir reports whether a directory is skipped while scanning folders.
func skipDir(name string) bool {
	return name == "node_modules" || (strings.HasPrefix(name, ".") && len(name) > 1)
}

// FileItem is an entry of the sidebar file list.
type FileItem struct {
	Path    string `json:"path"`
	Name    string `json:"name"`
	Dir     string `json:"dir"`
	Root    string `json:"root"` // folder the file was found in, "" for opened files
	Missing bool   `json:"missing"`
}

// Snapshot is the shared file list.
type Snapshot struct {
	Folders []string   `json:"folders"`
	Files   []FileItem `json:"files"`
}

// Contents are the versions of a document.
type Contents struct {
	Initial  []byte
	Baseline []byte
	Current  []byte
	Missing  bool
	Version  int
}

type doc struct {
	path     string
	initial  []byte
	baseline []byte
	current  []byte
	missing  bool
	version  int
}

// Workspace is safe for concurrent use.
type Workspace struct {
	mu          sync.Mutex
	docs        map[string]*doc
	files       map[string]bool            // explicitly opened files
	folders     map[string]map[string]bool // folder -> markdown files found in it
	dirs        map[string][]string        // folder -> its directories (watched)
	remote      map[string]bool            // folder -> on a network volume (also polled)
	done        chan struct{}
	watcher     *fsnotify.Watcher
	watched     map[string]bool
	timers      map[string]*time.Timer
	onDoc       func(path string)
	onList      func()
	closed      bool
	watchErrors int
}

// New creates a workspace. onDocChanged is called (from a background
// goroutine) when a loaded document changes on disk; onListChanged when the
// file list changes.
func New(onDocChanged func(path string), onListChanged func()) (*Workspace, error) {
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}
	ws := &Workspace{
		docs:    map[string]*doc{},
		files:   map[string]bool{},
		folders: map[string]map[string]bool{},
		dirs:    map[string][]string{},
		remote:  map[string]bool{},
		done:    make(chan struct{}),
		watcher: w,
		watched: map[string]bool{},
		timers:  map[string]*time.Timer{},
		onDoc:   onDocChanged,
		onList:  onListChanged,
	}
	if ws.onDoc == nil {
		ws.onDoc = func(string) {}
	}
	if ws.onList == nil {
		ws.onList = func() {}
	}
	go ws.loop()
	go ws.pollLoop()
	return ws, nil
}

// Close stops watching.
func (ws *Workspace) Close() error {
	ws.mu.Lock()
	if ws.closed {
		ws.mu.Unlock()
		return nil
	}
	ws.closed = true
	for _, t := range ws.timers {
		t.Stop()
	}
	close(ws.done)
	ws.mu.Unlock()
	return ws.watcher.Close()
}

// Canonical returns the cleaned absolute form of path.
func Canonical(path string) string {
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	return filepath.Clean(path)
}

// OpenFile adds a file to the list and loads it.
func (ws *Workspace) OpenFile(path string) (string, error) {
	path = Canonical(path)
	st, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if st.IsDir() {
		return "", errors.New("is a directory: " + path)
	}
	ws.mu.Lock()
	_, err = ws.loadLocked(path)
	if err != nil {
		ws.mu.Unlock()
		return "", err // not listed: binary, too large, unreadable
	}
	added := !ws.files[path]
	ws.files[path] = true
	ws.refreshWatchesLocked()
	ws.mu.Unlock()
	if err != nil {
		return "", err
	}
	if added {
		ws.onList()
	}
	return path, nil
}

// OpenFolder adds a folder (scanned recursively, watched for new files) and
// returns the Markdown files found in it, sorted.
func (ws *Workspace) OpenFolder(path string) (string, []string, error) {
	path = Canonical(path)
	st, err := os.Stat(path)
	if err != nil {
		return "", nil, err
	}
	if !st.IsDir() {
		return "", nil, errors.New("not a directory: " + path)
	}
	found, dirs := scanFolder(path)
	remote := remoteCheck(path)
	ws.mu.Lock()
	ws.folders[path] = found
	ws.dirs[path] = dirs
	ws.remote[path] = remote
	ws.refreshWatchesLocked()
	ws.mu.Unlock()
	ws.onList()
	files := make([]string, 0, len(found))
	for f := range found {
		files = append(files, f)
	}
	sort.Strings(files)
	return path, files, nil
}

// inFolderLocked reports whether path is inside an opened folder.
func (ws *Workspace) inFolderLocked(path string) bool {
	for f := range ws.folders {
		if isUnder(path, f) {
			return true
		}
	}
	return false
}

// Remove removes a file or folder from the list. With a folder go all
// opened files in it, whether opened before or after it, unless another opened
// folder contains them.
func (ws *Workspace) Remove(path string) {
	path = Canonical(path)
	ws.mu.Lock()
	delete(ws.files, path)
	_, isFolder := ws.folders[path]
	delete(ws.folders, path)
	if isFolder {
		for p := range ws.files {
			if isUnder(p, path) && !ws.inFolderLocked(p) {
				delete(ws.files, p)
			}
		}
	}
	delete(ws.dirs, path)
	delete(ws.remote, path)
	ws.refreshWatchesLocked()
	ws.mu.Unlock()
	ws.onList()
}

// CloseFile takes a file that was opened by itself off the list. A file found
// in an opened folder stays listed.
func (ws *Workspace) CloseFile(path string) {
	path = Canonical(path)
	ws.mu.Lock()
	drop := ws.files[path]
	for _, found := range ws.folders {
		if found[path] {
			drop = false
		}
	}
	if drop {
		delete(ws.files, path)
		ws.refreshWatchesLocked()
	}
	ws.mu.Unlock()
	if drop {
		ws.onList()
	}
}

// Snapshot returns the file list: opened files plus files found in folders,
// sorted by directory then name.
func (ws *Workspace) Snapshot() Snapshot {
	ws.mu.Lock()
	defer ws.mu.Unlock()
	seen := map[string]bool{}
	s := Snapshot{Folders: []string{}, Files: []FileItem{}}
	add := func(p, root string) {
		if seen[p] {
			return
		}
		seen[p] = true
		item := FileItem{Path: p, Name: filepath.Base(p), Dir: filepath.Dir(p), Root: root}
		if d, ok := ws.docs[p]; ok {
			item.Missing = d.missing
		}
		s.Files = append(s.Files, item)
	}
	folders := make([]string, 0, len(ws.folders))
	for f := range ws.folders {
		folders = append(folders, f)
	}
	sort.Strings(folders)
	s.Folders = folders
	for _, f := range folders {
		for p := range ws.folders[f] {
			add(p, f)
		}
	}
	for p := range ws.files {
		add(p, "")
	}
	sort.Slice(s.Files, func(i, j int) bool {
		a, b := s.Files[i], s.Files[j]
		if a.Dir != b.Dir {
			return strings.ToLower(a.Dir) < strings.ToLower(b.Dir)
		}
		return strings.ToLower(a.Name) < strings.ToLower(b.Name)
	})
	return s
}

// WikiCandidates returns the Markdown files a wiki link in docPath may point
// to: the files of the outermost opened folder that contains the document,
// or else the Markdown files next to it (not in subfolders).
func (ws *Workspace) WikiCandidates(docPath string) []string {
	docPath = Canonical(docPath)
	ws.mu.Lock()
	root := ""
	for f := range ws.folders {
		if isUnder(docPath, f) && (root == "" || len(f) < len(root)) {
			root = f
		}
	}
	if root != "" {
		files := make([]string, 0, len(ws.folders[root]))
		for p := range ws.folders[root] {
			files = append(files, p)
		}
		ws.mu.Unlock()
		sort.Strings(files)
		return files
	}
	ws.mu.Unlock()
	dir := filepath.Dir(docPath)
	if safepath.IsNetwork(dir) {
		return nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var files []string
	for _, e := range entries {
		if !e.IsDir() && IsMarkdown(e.Name()) {
			files = append(files, filepath.Join(dir, e.Name()))
		}
	}
	return files
}

// isUnder reports whether path is inside dir (case-insensitive, as on
// Windows and macOS).
func isUnder(path, dir string) bool {
	if len(path) <= len(dir) || !strings.EqualFold(path[:len(dir)], dir) {
		return false
	}
	return os.IsPathSeparator(path[len(dir)]) || os.IsPathSeparator(dir[len(dir)-1])
}

// Get returns the contents of a document, loading it if needed.
func (ws *Workspace) Get(path string) (Contents, error) {
	path = Canonical(path)
	ws.mu.Lock()
	defer ws.mu.Unlock()
	d, err := ws.loadLocked(path)
	if err != nil {
		return Contents{}, err
	}
	ws.refreshWatchesLocked()
	return Contents{Initial: d.initial, Baseline: d.baseline, Current: d.current, Missing: d.missing, Version: d.version}, nil
}

// Peek returns the current content of a loaded document without loading or
// watching anything.
func (ws *Workspace) Peek(path string) ([]byte, bool) {
	path = Canonical(path)
	ws.mu.Lock()
	defer ws.mu.Unlock()
	if d, ok := ws.docs[path]; ok {
		return d.current, true
	}
	return nil, false
}

// SetBaseline makes the current content the diff baseline of a document.
func (ws *Workspace) SetBaseline(path string) {
	path = Canonical(path)
	ws.mu.Lock()
	if d, ok := ws.docs[path]; ok {
		d.baseline = d.current
		d.version++
	}
	ws.mu.Unlock()
	ws.onDoc(path)
}

// Reload re-reads a document from disk now.
func (ws *Workspace) Reload(path string) {
	ws.reload(Canonical(path))
}

func (ws *Workspace) loadLocked(path string) (*doc, error) {
	if d, ok := ws.docs[path]; ok {
		return d, nil
	}
	b, err := ReadDoc(path)
	if err != nil {
		return nil, err
	}
	d := &doc{path: path, initial: b, baseline: b, current: b}
	ws.docs[path] = d
	return d, nil
}

// scanFolder returns the Markdown files under root and its directories
// (root included), in one walk.
func scanFolder(root string) (map[string]bool, []string) {
	found := map[string]bool{}
	var dirs []string
	_ = filepath.WalkDir(root, func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			if e != nil && e.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if e.IsDir() {
			if p != root && skipDir(e.Name()) {
				return filepath.SkipDir
			}
			dirs = append(dirs, p)
			return nil
		}
		if IsMarkdown(p) { // folders list Markdown files only
			found[p] = true
		}
		return nil
	})
	return found, dirs
}

// refreshWatchesLocked makes the watched directory set match what is needed:
// the directories of loaded documents and all directories under folders. It
// reports whether a directory started being watched.
func (ws *Workspace) refreshWatchesLocked() bool {
	if ws.closed {
		return false
	}
	want := map[string]bool{}
	for p := range ws.docs {
		want[filepath.Dir(p)] = true
	}
	for p := range ws.files {
		want[filepath.Dir(p)] = true
	}
	for _, ds := range ws.dirs {
		for _, d := range ds {
			want[d] = true
		}
	}
	for d := range ws.watched {
		if !want[d] {
			_ = ws.watcher.Remove(d)
			delete(ws.watched, d)
		}
	}
	added := false
	for d := range want {
		if !ws.watched[d] {
			if err := ws.watcher.Add(d); err == nil {
				ws.watched[d] = true
				added = true
			} else {
				ws.watchErrors++
			}
		}
	}
	return added
}

func (ws *Workspace) loop() {
	for {
		select {
		case ev, ok := <-ws.watcher.Events:
			if !ok {
				return
			}
			ws.handle(ev)
		case _, ok := <-ws.watcher.Errors:
			if !ok {
				return
			}
			// typically an overflow of the notification buffer (many changes
			// at once, network shares): events were lost, so look again
			ws.schedule("all", ws.rescanAll)
		}
	}
}

// rescanAll rescans every folder and re-reads every loaded document (only
// actual changes are reported).
func (ws *Workspace) rescanAll() {
	ws.mu.Lock()
	roots := make([]string, 0, len(ws.folders))
	for f := range ws.folders {
		roots = append(roots, f)
	}
	docs := make([]string, 0, len(ws.docs))
	for p := range ws.docs {
		docs = append(docs, p)
	}
	ws.mu.Unlock()
	for _, r := range roots {
		ws.rescan(r)
	}
	for _, p := range docs {
		ws.reload(p)
	}
}

// PollInterval is how often folders and documents on network volumes are
// checked, as their change notifications are unreliable (missing, or not
// sent for changes made by other machines).
var PollInterval = 5 * time.Second

// remoteCheck decides which paths are polled (replaced in tests).
var remoteCheck = isRemote

type fileStamp struct {
	mod     time.Time
	size    int64
	missing bool
}

func stampOf(p string) fileStamp {
	st, err := os.Stat(p)
	if err != nil {
		return fileStamp{missing: true}
	}
	return fileStamp{mod: st.ModTime(), size: st.Size()}
}

// pollLoop rescans the folders on network volumes and re-reads the loaded
// documents there whose time stamp or size changed. A folder that takes long
// to scan is polled less often (at most 10% of the time spent scanning).
func (ws *Workspace) pollLoop() {
	t := time.NewTicker(PollInterval)
	defer t.Stop()
	nextDue := map[string]time.Time{}
	remoteDoc := map[string]bool{}
	stamps := map[string]fileStamp{}
	for {
		select {
		case <-ws.done:
			return
		case <-t.C:
		}
		ws.mu.Lock()
		var roots, docs []string
		for f, r := range ws.remote {
			if r {
				roots = append(roots, f)
			}
		}
		for p := range ws.docs {
			docs = append(docs, p)
		}
		ws.mu.Unlock()

		now := time.Now()
		for _, r := range roots {
			if now.Before(nextDue[r]) {
				continue
			}
			start := time.Now()
			ws.rescan(r)
			nextDue[r] = start.Add(max(PollInterval, 10*time.Since(start)))
		}
		for _, p := range docs {
			r, ok := remoteDoc[p]
			if !ok {
				r = remoteCheck(filepath.Dir(p))
				remoteDoc[p] = r
			}
			if !r {
				continue
			}
			s := stampOf(p)
			if prev, ok := stamps[p]; ok && prev != s {
				ws.reload(p)
			}
			stamps[p] = s
		}
	}
}

func (ws *Workspace) schedule(key string, f func()) {
	ws.mu.Lock()
	defer ws.mu.Unlock()
	if ws.closed {
		return
	}
	if t, ok := ws.timers[key]; ok {
		t.Stop()
	}
	ws.timers[key] = time.AfterFunc(Debounce, func() {
		ws.mu.Lock()
		delete(ws.timers, key)
		ws.mu.Unlock()
		f()
	})
}

func (ws *Workspace) handle(ev fsnotify.Event) {
	path := filepath.Clean(ev.Name)
	ws.mu.Lock()
	_, isDoc := ws.docs[path]
	listed := IsMarkdown(path)
	var roots []string
	for f := range ws.folders {
		if path == f || isUnder(path, f) { // f may end with a separator (drive root "Z:\")
			roots = append(roots, f)
		}
	}
	ws.mu.Unlock()

	if isDoc {
		ws.schedule("doc:"+path, func() { ws.reload(path) })
	} else if len(roots) > 0 && listed && (ev.Has(fsnotify.Write) || ev.Has(fsnotify.Create)) {
		// not loaded, but listed: content consumers (grep) need to know
		ws.schedule("doc:"+path, func() { ws.onDoc(path) })
	}
	// Folder membership changes on create/remove/rename (files or directories).
	if len(roots) > 0 && (ev.Has(fsnotify.Create) || ev.Has(fsnotify.Remove) || ev.Has(fsnotify.Rename)) {
		for _, r := range roots {
			r := r
			ws.schedule("folder:"+r, func() { ws.rescan(r) })
		}
	}
}

func (ws *Workspace) reload(path string) {
	b, err := ReadDoc(path)
	ws.mu.Lock()
	d, ok := ws.docs[path]
	if !ok {
		ws.mu.Unlock()
		return
	}
	changed := false
	listChanged := false
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) && !d.missing {
			d.missing = true
			d.version++
			changed, listChanged = true, true
		}
	} else {
		if d.missing {
			d.missing = false
			listChanged = true
			changed = true
		}
		if !bytes.Equal(b, d.current) {
			d.current = b
			changed = true
		}
		if changed {
			d.version++
		}
	}
	ws.mu.Unlock()
	if changed {
		ws.onDoc(path)
	}
	if listChanged {
		ws.onList()
	}
}

func (ws *Workspace) rescan(root string) {
	found, dirs := scanFolder(root)
	ws.mu.Lock()
	old, ok := ws.folders[root]
	if !ok {
		ws.mu.Unlock()
		return
	}
	same := len(old) == len(found)
	if same {
		for p := range found {
			if !old[p] {
				same = false
				break
			}
		}
	}
	ws.folders[root] = found
	ws.dirs[root] = dirs
	added := ws.refreshWatchesLocked()
	ws.mu.Unlock()
	if !same {
		ws.onList()
	}
	if added {
		// files created in a new directory between the scan and the start of
		// its watch sent no event: look once more
		ws.schedule("folder:"+root, func() { ws.rescan(root) })
	}
}
