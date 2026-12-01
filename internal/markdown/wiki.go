package markdown

import (
	"bytes"
	"net/url"
	"path/filepath"
	"sort"
	"strings"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// Obsidian-style wiki links: [[note]], [[note|label]], [[note#heading]],
// [[#heading]], [[folder/note]]. A resolved link becomes an ordinary link
// (a.mdv-wikilink, handled like [label](path#anchor)); an unresolved one a
// span.mdv-wikilink.is-unresolved. Embeds (![[...]]) are left as text.

// WikiResolver returns the absolute path of the Markdown file a wiki link
// target (without heading) names, or "" when there is none.
type WikiResolver func(target string) string

// Option configures Render and RenderDiff.
type Option func(*options)

type options struct {
	wiki WikiResolver
}

// WithWiki resolves wiki links with r. Without it, wiki links are shown
// unresolved.
func WithWiki(r WikiResolver) Option {
	return func(o *options) { o.wiki = r }
}

func collectOptions(opts []Option) options {
	var o options
	for _, f := range opts {
		f(&o)
	}
	return o
}

// KindWikiUnresolved is a wiki link whose target was not found.
var KindWikiUnresolved = ast.NewNodeKind("WikiUnresolved")

type wikiUnresolved struct {
	ast.BaseInline
	target string
}

func (n *wikiUnresolved) Kind() ast.NodeKind            { return KindWikiUnresolved }
func (n *wikiUnresolved) Dump(source []byte, level int) { ast.DumpHelper(n, source, level, nil, nil) }

type wikiRenderer struct{}

func (wikiRenderer) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(KindWikiUnresolved, func(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering {
			n := node.(*wikiUnresolved)
			_, _ = w.WriteString(`<span class="mdv-wikilink is-unresolved" title="`)
			_, _ = w.Write(util.EscapeHTML([]byte("Not found: " + n.target)))
			_, _ = w.WriteString(`">`)
		} else {
			_, _ = w.WriteString(`</span>`)
		}
		return ast.WalkContinue, nil
	})
}

type wikiParser struct {
	resolve WikiResolver
}

func (wikiParser) Trigger() []byte { return []byte{'['} }

func (p wikiParser) Parse(parent ast.Node, block text.Reader, pc parser.Context) ast.Node {
	line, _ := block.PeekLine()
	if !bytes.HasPrefix(line, []byte("[[")) || block.PrecendingCharacter() == '!' {
		return nil
	}
	end := bytes.Index(line[2:], []byte("]]"))
	if end < 0 {
		return nil
	}
	inner := string(line[2 : 2+end])
	if strings.TrimSpace(inner) == "" || strings.ContainsAny(inner, "[]\n") {
		return nil
	}
	target, label := splitWiki(inner)
	name, heading := splitWikiHeading(target)
	if name == "" && heading == "" {
		return nil
	}
	block.Advance(end + 4)

	if label == "" {
		switch {
		case name == "":
			label = heading
		case heading != "":
			label = name + " > " + heading
		default:
			label = name
		}
	}
	text := ast.NewString([]byte(label))

	frag := ""
	if heading != "" && !strings.HasPrefix(heading, "^") { // ^block references are not supported
		frag = "#" + url.PathEscape(Slugify(heading))
	}
	if name == "" {
		if frag == "" {
			return nil
		}
		link := ast.NewLink()
		link.Destination = []byte(frag)
		link.SetAttributeString("class", []byte("mdv-wikilink"))
		link.AppendChild(link, text)
		return link
	}
	abs := ""
	if p.resolve != nil {
		abs = p.resolve(name)
	}
	if abs == "" {
		n := &wikiUnresolved{target: target}
		n.AppendChild(n, text)
		return n
	}
	link := ast.NewLink()
	// an absolute path with '/' separators; linkTransformer turns it into
	// data-mdv-path / data-mdv-anchor like any local link
	link.Destination = []byte(escapePath(filepath.ToSlash(abs)) + frag)
	link.SetAttributeString("class", []byte("mdv-wikilink"))
	link.AppendChild(link, text)
	return link
}

func escapePath(p string) string {
	parts := strings.Split(p, "/")
	for i, s := range parts {
		parts[i] = url.PathEscape(s)
	}
	return strings.Join(parts, "/")
}

// splitWiki splits "target|label" (also "target\|label", as written in
// table cells).
func splitWiki(s string) (string, string) {
	t, label, _ := strings.Cut(s, "|")
	t = strings.TrimSuffix(t, `\`)
	return strings.TrimSpace(t), strings.TrimSpace(label)
}

// splitWikiHeading splits "note#heading" (the last of nested "#a#b").
func splitWikiHeading(s string) (string, string) {
	name, rest, found := strings.Cut(s, "#")
	if !found {
		return strings.TrimSpace(s), ""
	}
	hs := strings.Split(rest, "#")
	return strings.TrimSpace(name), strings.TrimSpace(hs[len(hs)-1])
}

// ResolveWiki picks the file a wiki link target names among candidates (the
// Markdown files of the folder the document belongs to). The target matches
// a file by name without extension, or by the end of its path
// ("folder/note"), ignoring case; "./x" and "../x" are relative to the
// document. With several matches: the document's own folder first, then the
// shallowest path, then by name.
func ResolveWiki(target, docPath string, candidates []string) string {
	t := strings.ReplaceAll(strings.TrimSpace(target), `\`, "/")
	t = strings.TrimPrefix(t, "/")
	if t == "" {
		return ""
	}
	docDir := filepath.Dir(docPath)
	if strings.HasPrefix(t, "./") || strings.HasPrefix(t, "../") {
		want := filepath.Clean(filepath.Join(docDir, filepath.FromSlash(t)))
		for _, c := range candidates {
			if strings.EqualFold(c, want) || strings.EqualFold(trimMarkdownExt(c), want) {
				return c
			}
		}
		return ""
	}
	lt := strings.ToLower(t)
	withExt := hasMarkdownExt(lt)
	var matches []string
	for _, c := range candidates {
		p := strings.ToLower(filepath.ToSlash(c))
		if !withExt {
			p = trimMarkdownExt(p)
		}
		if p == lt || strings.HasSuffix(p, "/"+lt) {
			matches = append(matches, c)
		}
	}
	if len(matches) == 0 {
		return ""
	}
	sort.SliceStable(matches, func(i, j int) bool {
		a, b := matches[i], matches[j]
		sa, sb := strings.EqualFold(filepath.Dir(a), docDir), strings.EqualFold(filepath.Dir(b), docDir)
		if sa != sb {
			return sa
		}
		da, db := strings.Count(filepath.ToSlash(a), "/"), strings.Count(filepath.ToSlash(b), "/")
		if da != db {
			return da < db
		}
		return strings.ToLower(a) < strings.ToLower(b)
	})
	return matches[0]
}

var markdownExts = []string{".md", ".markdown"}

func hasMarkdownExt(p string) bool {
	for _, e := range markdownExts {
		if strings.HasSuffix(strings.ToLower(p), e) {
			return true
		}
	}
	return false
}

func trimMarkdownExt(p string) string {
	for _, e := range markdownExts {
		if strings.HasSuffix(strings.ToLower(p), e) {
			return p[:len(p)-len(e)]
		}
	}
	return p
}
