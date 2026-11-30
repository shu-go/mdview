package markdown

import (
	"fmt"
	"strings"
	"testing"
)

func TestRenderTextBlocks(t *testing.T) {
	src := "first line\r\n  indented <b>&amp;\r\n\r\n\r\nsecond # not a heading\n*not em*\n"
	r := RenderText([]byte(src))
	line := func(n int, s string) string {
		return fmt.Sprintf(`<span class="mdv-text-line" data-line="%d">%s`+"\n</span>", n, s)
	}
	want := `<p class="mdv-text-block" data-line="1">` + line(1, "first line") + line(2, "  indented &lt;b&gt;&amp;amp;") + "</p>\n" +
		`<p class="mdv-text-block mdv-text-blank" data-line="3">` + line(3, "") + line(4, "") + "</p>\n" +
		`<p class="mdv-text-block" data-line="5">` + line(5, "second # not a heading") + line(6, "*not em*") + "</p>\n"
	if r.HTML != want {
		t.Errorf("got\n%s\nwant\n%s", r.HTML, want)
	}
	if len(r.Headings) != 0 || r.Changes != 0 {
		t.Errorf("headings %v changes %d", r.Headings, r.Changes)
	}
}

func TestRenderTextBlankLines(t *testing.T) {
	// leading, whitespace-only and trailing blank lines all keep their number
	r := RenderText([]byte("\na\n  \n\nb\n\n"))
	for n := 1; n <= 6; n++ {
		if !strings.Contains(r.HTML, fmt.Sprintf(`<span class="mdv-text-line" data-line="%d">`, n)) {
			t.Errorf("line %d missing:\n%s", n, r.HTML)
		}
	}
	if got := strings.Count(r.HTML, "mdv-text-blank"); got != 3 {
		t.Errorf("blank runs = %d, want 3 (before a, between, after b):\n%s", got, r.HTML)
	}
	// a blank line ends a chunk run: the paragraph after it is not a continuation
	if strings.Contains(r.HTML, "mdv-text-block-cont") {
		t.Errorf("no continuation expected:\n%s", r.HTML)
	}
}

func TestRenderTextLinks(t *testing.T) {
	r := RenderText([]byte("参照：https://example.com/a?b=1&c=2。\njavascript:alert(1) http//x\n"))
	mustContain(t, r.HTML, `参照：<a href="https://example.com/a?b=1&amp;c=2">https://example.com/a?b=1&amp;c=2</a>。`, "javascript:alert(1) http//x")
	if strings.Count(r.HTML, "<a ") != 1 {
		t.Errorf("only the http URL is a link:\n%s", r.HTML)
	}
}

func TestRenderTextChunks(t *testing.T) {
	var b strings.Builder
	for i := 1; i <= 300; i++ {
		fmt.Fprintf(&b, "log line %d\n", i)
	}
	r := RenderText([]byte(b.String()))
	n := strings.Count(r.HTML, `<p class="mdv-text-block`)
	if n < 300/textChunkMax || n > 300/textChunkMin {
		t.Errorf("unexpected number of chunks: %d", n)
	}
	if strings.Count(r.HTML, `class="mdv-text-block"`) != 1 || strings.Count(r.HTML, "mdv-text-block-cont") != n-1 {
		t.Errorf("chunks after the first continue the paragraph:\n%s", r.HTML)
	}
	if strings.Count(r.HTML, "log line") != 300 {
		t.Error("lines lost")
	}
}

func TestRenderTextDiff(t *testing.T) {
	var b strings.Builder
	for i := 1; i <= 300; i++ {
		fmt.Fprintf(&b, "log line %d\n", i)
	}
	base := b.String()
	// a line inserted near the top changes only the chunk around it
	changed := strings.Replace(base, "log line 5\n", "log line 5\ninserted\n", 1)
	r := RenderTextDiff([]byte(base), []byte(changed))
	if r.Changes != 1 || strings.Count(r.HTML, "mdv-diff-ins") != 1 || strings.Count(r.HTML, "mdv-diff-del") != 1 {
		t.Errorf("one changed chunk expected: changes=%d\n%s", r.Changes, r.HTML)
	}
	r = RenderTextDiff([]byte("a\n\nb\n"), []byte("a\n\nb\n\nc\n"))
	if r.Changes != 1 || !strings.Contains(r.HTML, `<p class="mdv-text-block" data-line="5"><span class="mdv-text-line" data-line="5">c`) ||
		!strings.Contains(r.HTML, `<div class="mdv-diff-ins">`+"\n"+`<p class="mdv-text-block mdv-text-blank" data-line="4">`) {
		t.Errorf("appended blank line and block:\n%s", r.HTML)
	}
	// an added blank line is a change of the blank run only
	r = RenderTextDiff([]byte("a\n\nb\n"), []byte("a\n\n\nb\n"))
	if r.Changes != 1 || strings.Count(r.HTML, "mdv-diff-ins") != 1 || !strings.Contains(r.HTML, `<span class="mdv-text-line" data-line="4">b`) {
		t.Errorf("added blank line:\n%s", r.HTML)
	}
	// line numbers shift after an inserted line, but only the paragraph with
	// the new line is changed
	r = RenderTextDiff([]byte("a\nb\n\nc\n\nd\n"), []byte("a\nnew\nb\n\nc\n\nd\n"))
	if r.Changes != 1 || strings.Count(r.HTML, "mdv-diff-ins") != 1 {
		t.Errorf("line numbers must not count as changes: %d\n%s", r.Changes, r.HTML)
	}
	if !strings.Contains(r.HTML, `<span class="mdv-text-line" data-line="7">d`) {
		t.Errorf("shifted line number:\n%s", r.HTML)
	}
}
