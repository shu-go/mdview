package markdown

import (
	"path/filepath"
	"testing"
)

func TestResolveWiki(t *testing.T) {
	root := filepath.FromSlash("/vault")
	p := func(s string) string { return filepath.Join(root, filepath.FromSlash(s)) }
	cands := []string{
		p("Note.md"),
		p("a/Note.md"),
		p("a/b/Note.md"),
		p("a/Other.md"),
		p("b/Other.md"),
		p("z/Deep.markdown"),
	}
	cases := []struct {
		target, doc, want string
	}{
		{"Note", p("x.md"), p("Note.md")},            // shallowest
		{"note", p("a/b/x.md"), p("a/b/Note.md")},    // own folder first, any case
		{"Other", p("x.md"), p("a/Other.md")},        // same depth: by name
		{"b/Other", p("x.md"), p("b/Other.md")},      // end of the path
		{"a/b/Note.md", p("x.md"), p("a/b/Note.md")}, // with extension
		{"Deep", p("x.md"), p("z/Deep.markdown")},    // .markdown
		{"./Other", p("b/x.md"), p("b/Other.md")},    // relative to the document
		{"../Note", p("a/b/x.md"), p("a/Note.md")},   // relative to the document
		{"Missing", p("x.md"), ""},                   // not found
		{"ote", p("x.md"), ""},                       // no partial names
		{`a\Other`, p("x.md"), p("a/Other.md")},      // backslash separators
	}
	for _, c := range cases {
		if got := ResolveWiki(c.target, c.doc, cands); got != c.want {
			t.Errorf("ResolveWiki(%q, %q) = %q, want %q", c.target, c.doc, got, c.want)
		}
	}
}

func TestWikiLinks(t *testing.T) {
	root, _ := filepath.Abs(filepath.FromSlash("/vault")) // absolute on Windows too (drive)
	doc := filepath.Join(root, "doc.md")
	target := filepath.Join(root, "sub", "Note 1.md")
	resolve := WithWiki(func(s string) string {
		if s == "Note 1" || s == "sub/Note 1" {
			return target
		}
		return ""
	})
	src := "[[Note 1]] [[sub/Note 1|label]] [[Note 1#見出し A]] [[#Local Head]] [[Gone]] `[[code]]` ![[embed]]\n\n" +
		"| a | b |\n|---|---|\n| [[Note 1\\|cell]] | x |\n"
	h := Render([]byte(src), doc, resolve).HTML
	mustContain(t, h,
		`class="mdv-wikilink"`,
		`data-mdv-path="`+target+`"`,
		`>Note 1</a>`,
		`>label</a>`,
		`data-mdv-anchor="見出し-a"`,
		`>Note 1 &gt; 見出し A</a>`,
		`data-mdv-anchor="local-head"`,
		`<span class="mdv-wikilink is-unresolved" title="Not found: Gone">Gone</span>`,
		`<code>[[code]]</code>`,
		`![[embed]]`,
		`>cell</a>`,
	)

	// without a resolver every file link is unresolved
	h = Render([]byte("[[Note 1]]"), doc).HTML
	mustContain(t, h, `is-unresolved`)
	mustNotContain(t, h, `data-mdv-path`)
}
