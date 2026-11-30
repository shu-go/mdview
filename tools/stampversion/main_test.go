package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReplaceVersion(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{`"FileVersion": "0.0.0",`, `"FileVersion": "1.7.1",`},
		{`<string>0.0.0</string>`, `<string>1.7.1</string>`},
		{`version: "0.0.0"`, `version: "1.7.1"`},
		{`MinVersion="10.0.0.0"`, `MinVersion="10.0.0.0"`}, // longer number: untouched
		{`LSMinimumSystemVersion 10.0.0`, `LSMinimumSystemVersion 10.0.0`},
		{`0.0.0`, `1.7.1`},
	} {
		if got := replaceVersion(c.in, "0.0.0", "1.7.1"); got != c.want {
			t.Errorf("replaceVersion(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestRunStampsCopies(t *testing.T) {
	build := t.TempDir()
	write := func(rel, s string) {
		p := filepath.Join(build, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("config.yml", "info:\n  version: \"0.0.0\"\n")
	for _, f := range files[1:] {
		write(f, "v=0.0.0;")
	}
	out := filepath.Join(t.TempDir(), "stamped")
	if err := run("1.7.1", build, out); err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		b, err := os.ReadFile(filepath.Join(out, f))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(b), "1.7.1") || strings.Contains(string(b), "0.0.0") {
			t.Errorf("%s not stamped: %s", f, b)
		}
	}
	// the originals are left alone
	if b, _ := os.ReadFile(filepath.Join(build, "windows/info.json")); string(b) != "v=0.0.0;" {
		t.Errorf("original changed: %s", b)
	}
	// no usable version: copies keep the config version
	if err := run("887dd9a", build, out); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(out, "windows/info.json")); string(b) != "v=0.0.0;" {
		t.Errorf("fallback stamped: %s", b)
	}
}
