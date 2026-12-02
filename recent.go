package main

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// EvRecentChanged is emitted with RecentList when the list changes.
const EvRecentChanged = "recent:changed"

const (
	recentFileName = "recent.json"
	recentMax      = 10
)

// RecentList holds the recently opened files and folders, newest first.
// Pinned entries are never pushed out and do not count towards recentMax.
// Stored in opening order; Recent() returns the pinned entries first.
type RecentList struct {
	Files         []string `json:"files"`
	Folders       []string `json:"folders"`
	PinnedFiles   []string `json:"pinnedFiles"`
	PinnedFolders []string `json:"pinnedFolders"`
}

func (r *RecentList) normalize() {
	for _, l := range []*[]string{&r.Files, &r.Folders, &r.PinnedFiles, &r.PinnedFolders} {
		if *l == nil {
			*l = []string{}
		}
	}
	// a pinned entry is always in its list
	r.PinnedFiles = keepIn(r.PinnedFiles, r.Files)
	r.PinnedFolders = keepIn(r.PinnedFolders, r.Folders)
}

func containsPath(list []string, p string) bool {
	for _, q := range list {
		if samePath(p, q) {
			return true
		}
	}
	return false
}

// keepIn returns the entries of pinned that are in list.
func keepIn(pinned, list []string) []string {
	out := []string{}
	for _, p := range pinned {
		if containsPath(list, p) && !containsPath(out, p) {
			out = append(out, p)
		}
	}
	return out
}

// trimRecent keeps every pinned entry and the newest recentMax others.
func trimRecent(list, pinned []string) []string {
	out := list[:0:0]
	n := 0
	for _, p := range list {
		if containsPath(pinned, p) {
			out = append(out, p)
		} else if n < recentMax {
			out = append(out, p)
			n++
		}
	}
	return out
}

// pinnedFirst orders list with the pinned entries first, each part in its
// original (opening) order.
func pinnedFirst(list, pinned []string) []string {
	out := make([]string, 0, len(list))
	for _, p := range list {
		if containsPath(pinned, p) {
			out = append(out, p)
		}
	}
	for _, p := range list {
		if !containsPath(pinned, p) {
			out = append(out, p)
		}
	}
	return out
}

func samePath(a, b string) bool {
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// pushRecent moves (or adds) paths to the front of list, keeping the pinned
// entries and at most recentMax others. paths are in opening order; the last
// one ends up first.
func pushRecent(list, pinned []string, paths ...string) []string {
	for _, p := range paths {
		out := []string{p}
		for _, q := range list {
			if !samePath(p, q) {
				out = append(out, q)
			}
		}
		list = out
	}
	return trimRecent(list, pinned)
}

func dropRecent(list []string, p string) ([]string, bool) {
	out := list[:0:0]
	found := false
	for _, q := range list {
		if samePath(p, q) {
			found = true
			continue
		}
		out = append(out, q)
	}
	return out, found
}

func loadRecent(path string) RecentList {
	var r RecentList
	if b, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(b, &r)
	}
	r.normalize()
	r.Files = trimRecent(r.Files, r.PinnedFiles)
	r.Folders = trimRecent(r.Folders, r.PinnedFolders)
	return r
}

func saveRecent(path string, r RecentList) error {
	if path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}

func (a *App) recentPath() string {
	if a.settingsPath == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(a.settingsPath), recentFileName)
}

// recordRecent adds what OpenPaths opened to the recent lists.
func (a *App) recordRecent(res OpenResult) {
	if len(res.Files) == 0 && len(res.Folders) == 0 {
		return
	}
	a.mu.Lock()
	a.recent.Files = pushRecent(a.recent.Files, a.recent.PinnedFiles, res.Files...)
	a.recent.Folders = pushRecent(a.recent.Folders, a.recent.PinnedFolders, res.Folders...)
	r, path := a.recentCopy(), a.recentPath()
	a.mu.Unlock()
	_ = saveRecent(path, r)
	a.emitRecent(r)
}

// recentCopy returns the stored lists (opening order), for saving.
func (a *App) recentCopy() RecentList {
	return RecentList{
		Files:         append([]string{}, a.recent.Files...),
		Folders:       append([]string{}, a.recent.Folders...),
		PinnedFiles:   append([]string{}, a.recent.PinnedFiles...),
		PinnedFolders: append([]string{}, a.recent.PinnedFolders...),
	}
}

// recentView is what the frontend shows: pinned entries first.
func recentView(r RecentList) RecentList {
	r.Files = pinnedFirst(r.Files, r.PinnedFiles)
	r.Folders = pinnedFirst(r.Folders, r.PinnedFolders)
	return r
}

func (a *App) emitRecent(r RecentList) {
	if a.app != nil {
		a.app.Event.Emit(EvRecentChanged, recentView(r))
	}
}

// Recent returns the recently opened files and folders: pinned ones first,
// then newest first.
func (a *App) Recent() RecentList {
	a.mu.Lock()
	defer a.mu.Unlock()
	return recentView(a.recentCopy())
}

// PinRecent pins (or unpins) an entry of the recent files (folder=false) or
// folders. A pinned entry stays in the list however many others are opened.
func (a *App) PinRecent(path string, folder, pinned bool) {
	a.mu.Lock()
	list, pins := &a.recent.Files, &a.recent.PinnedFiles
	if folder {
		list, pins = &a.recent.Folders, &a.recent.PinnedFolders
	}
	if !containsPath(*list, path) || containsPath(*pins, path) == pinned {
		a.mu.Unlock()
		return
	}
	if pinned {
		*pins = append(*pins, path)
	} else {
		// trimmed with the next opened entry (it does not vanish under the mouse)
		*pins, _ = dropRecent(*pins, path)
	}
	r, rp := a.recentCopy(), a.recentPath()
	a.mu.Unlock()
	_ = saveRecent(rp, r)
	a.emitRecent(r)
}

// OpenRecent opens an entry of the recent lists. An entry that no longer
// exists is removed from the lists, unless it is pinned (a drive that is not
// connected now, a file being replaced).
func (a *App) OpenRecent(path string) (OpenResult, error) {
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		a.mu.Lock()
		if containsPath(a.recent.PinnedFiles, path) || containsPath(a.recent.PinnedFolders, path) {
			a.mu.Unlock()
			return OpenResult{}, errors.New("not found: " + path)
		}
		var f1, f2 bool
		a.recent.Files, f1 = dropRecent(a.recent.Files, path)
		a.recent.Folders, f2 = dropRecent(a.recent.Folders, path)
		r, rp := a.recentCopy(), a.recentPath()
		a.mu.Unlock()
		if f1 || f2 {
			_ = saveRecent(rp, r)
			a.emitRecent(r)
		}
		return OpenResult{}, errors.New("not found (removed from the recent list): " + path)
	}
	return a.OpenPaths([]string{path}), nil
}
