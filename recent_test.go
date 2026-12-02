package main

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestPushRecent(t *testing.T) {
	l := pushRecent(nil, nil, "a", "b")
	if !reflect.DeepEqual(l, []string{"b", "a"}) {
		t.Fatalf("got %v", l)
	}
	l = pushRecent(l, nil, "a")
	if !reflect.DeepEqual(l, []string{"a", "b"}) {
		t.Fatalf("moved to front: got %v", l)
	}
	for i := range 15 {
		l = pushRecent(l, nil, fmt.Sprint(i))
	}
	if len(l) != recentMax || l[0] != "14" || l[recentMax-1] != "5" {
		t.Fatalf("limit: got %v", l)
	}
}

func TestPushRecentPinned(t *testing.T) {
	pinned := []string{"old1", "old2"}
	l := []string{"old1", "old2"}
	for i := range 15 {
		l = pushRecent(l, pinned, fmt.Sprint(i))
	}
	// pinned entries stay and do not count towards the limit
	if len(l) != recentMax+2 || l[0] != "14" || l[recentMax-1] != "5" || l[recentMax] != "old1" || l[recentMax+1] != "old2" {
		t.Fatalf("got %v", l)
	}
	if got := pinnedFirst(l, pinned); !reflect.DeepEqual(got[:3], []string{"old1", "old2", "14"}) {
		t.Fatalf("pinned first: %v", got)
	}
}

func TestPinRecent(t *testing.T) {
	dir := t.TempDir()
	a := &App{settingsPath: filepath.Join(dir, "mdview.json")}
	a.recent = RecentList{Files: []string{"a.md", "b.md", "c.md"}, Folders: []string{"d"}}
	a.recent.normalize()
	a.PinRecent("c.md", false, true)
	a.PinRecent("x.md", false, true) // not in the list: ignored
	a.PinRecent("d", true, true)
	r := a.Recent()
	if !reflect.DeepEqual(r.Files, []string{"c.md", "a.md", "b.md"}) || !reflect.DeepEqual(r.PinnedFiles, []string{"c.md"}) || !reflect.DeepEqual(r.PinnedFolders, []string{"d"}) {
		t.Fatalf("pinned: %+v", r)
	}
	// saved in opening order, with the pins
	saved := loadRecent(a.recentPath())
	if !reflect.DeepEqual(saved.Files, []string{"a.md", "b.md", "c.md"}) || !reflect.DeepEqual(saved.PinnedFiles, []string{"c.md"}) {
		t.Fatalf("saved: %+v", saved)
	}
	a.PinRecent("c.md", false, false)
	if r := a.Recent(); !reflect.DeepEqual(r.Files, []string{"a.md", "b.md", "c.md"}) || len(r.PinnedFiles) != 0 {
		t.Fatalf("unpinned: %+v", r)
	}
}

func TestLoadRecentOldFormat(t *testing.T) {
	p := filepath.Join(t.TempDir(), "recent.json")
	if err := os.WriteFile(p, []byte(`{"files":["a"],"folders":[],"pinnedFiles":["a","gone"]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	r := loadRecent(p)
	if !reflect.DeepEqual(r.PinnedFiles, []string{"a"}) || r.PinnedFolders == nil {
		t.Fatalf("got %+v", r)
	}
}

func TestOpenRecentMissingPinned(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "gone.md")
	a := &App{settingsPath: filepath.Join(dir, "mdview.json")}
	a.recent = RecentList{Files: []string{missing}, PinnedFiles: []string{missing}}
	a.recent.normalize()
	if _, err := a.OpenRecent(missing); err == nil {
		t.Fatal("no error for a missing entry")
	}
	if got := a.Recent().Files; !reflect.DeepEqual(got, []string{missing}) {
		t.Fatalf("pinned entry removed: %v", got)
	}
}

func TestDropRecent(t *testing.T) {
	l, found := dropRecent([]string{"a", "b", "c"}, "b")
	if !found || !reflect.DeepEqual(l, []string{"a", "c"}) {
		t.Fatalf("got %v %v", l, found)
	}
	if _, found := dropRecent(l, "x"); found {
		t.Fatal("found missing entry")
	}
}

func TestOpenRecentMissing(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "gone.md")
	a := &App{settingsPath: filepath.Join(dir, "mdview.json")}
	a.recent = RecentList{Files: []string{missing, "x.md"}, Folders: []string{}}
	if _, err := a.OpenRecent(missing); err == nil {
		t.Fatal("no error for a missing entry")
	}
	if got := a.Recent().Files; !reflect.DeepEqual(got, []string{"x.md"}) {
		t.Fatalf("not removed: %v", got)
	}
	if got := loadRecent(a.recentPath()).Files; !reflect.DeepEqual(got, []string{"x.md"}) {
		t.Fatalf("not saved: %v", got)
	}
}
