package markdown

import (
	"bytes"
	"html"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// LaTeX math: $inline$, $$display$$ (inline or as a block of lines), and
// ```math fences (codeblock.go). The TeX source is written as escaped text
// into span.mdv-math / div.mdv-math.is-display; the frontend typesets it with
// KaTeX. Dollar signs follow the Pandoc / Obsidian rules so that prices are
// left alone: no space just inside the opening or closing '$', and no digit
// right after the closing one; "\$" is a literal dollar sign.

// KindMathInline is inline math ($...$, or $$...$$ inside a paragraph).
var KindMathInline = ast.NewNodeKind("MathInline")

type mathInline struct {
	ast.BaseInline
	source  []byte
	display bool
}

func (n *mathInline) Kind() ast.NodeKind            { return KindMathInline }
func (n *mathInline) Dump(source []byte, level int) { ast.DumpHelper(n, source, level, nil, nil) }

// KindMathBlock is a display math block: lines from "$$" to "$$".
var KindMathBlock = ast.NewNodeKind("MathBlock")

type mathBlock struct {
	ast.BaseBlock
	closed bool
}

func (n *mathBlock) Kind() ast.NodeKind            { return KindMathBlock }
func (n *mathBlock) IsRaw() bool                   { return true }
func (n *mathBlock) Dump(source []byte, level int) { ast.DumpHelper(n, source, level, nil, nil) }

type mathInlineParser struct{}

func (mathInlineParser) Trigger() []byte { return []byte{'$'} }

func (mathInlineParser) Parse(parent ast.Node, block text.Reader, pc parser.Context) ast.Node {
	line, _ := block.PeekLine()
	if len(line) < 2 || line[0] != '$' {
		return nil
	}
	if line[1] == '$' {
		// $$...$$ on one line: display math
		end := closingDollars(line, 2)
		if end < 0 || len(bytes.TrimSpace(line[2:end])) == 0 {
			return nil
		}
		block.Advance(end + 2)
		return &mathInline{source: bytes.TrimSpace(line[2:end]), display: true}
	}
	if isSpace(line[1]) {
		return nil
	}
	for i := 1; i < len(line); i++ {
		switch line[i] {
		case '\\':
			i++ // an escaped character, also "\$"
		case '\n', '\r':
			return nil
		case '$':
			if isSpace(line[i-1]) {
				continue
			}
			if i+1 < len(line) && line[i+1] >= '0' && line[i+1] <= '9' {
				continue
			}
			block.Advance(i + 1)
			return &mathInline{source: append([]byte(nil), line[1:i]...)}
		}
	}
	return nil
}

// closingDollars returns the index of the "$$" closing a display span that
// starts before from, skipping escaped characters, or -1.
func closingDollars(line []byte, from int) int {
	for i := from; i+1 < len(line); i++ {
		switch line[i] {
		case '\\':
			i++
		case '\n', '\r':
			return -1
		case '$':
			if line[i+1] == '$' {
				return i
			}
		}
	}
	return -1
}

func isSpace(b byte) bool { return b == ' ' || b == '\t' || b == '\n' || b == '\r' }

type mathBlockParser struct{}

func (mathBlockParser) Trigger() []byte { return []byte{'$'} }

func (mathBlockParser) Open(parent ast.Node, reader text.Reader, pc parser.Context) (ast.Node, parser.State) {
	line, seg := reader.PeekLine()
	pos := pc.BlockOffset()
	if pos < 0 || !bytes.HasPrefix(line[pos:], []byte("$$")) {
		return nil, parser.NoChildren
	}
	rest := line[pos+2:]
	if end := closingDollars(rest, 0); end >= 0 {
		// "$$ x $$" alone on its line is a block; with text after it, inline
		if len(bytes.TrimSpace(rest[end+2:])) != 0 || len(bytes.TrimSpace(rest[:end])) == 0 {
			return nil, parser.NoChildren
		}
		node := &mathBlock{closed: true}
		start := seg.Start + pos + 2
		node.Lines().Append(text.NewSegment(start, start+end))
		reader.AdvanceToEOL()
		return node, parser.NoChildren
	}
	if !hasClosingLine(reader) {
		return nil, parser.NoChildren // a stray "$$" must not swallow the rest of the document
	}
	node := &mathBlock{}
	if content := bytes.TrimSpace(rest); len(content) != 0 {
		start := seg.Start + pos + 2
		node.Lines().Append(text.NewSegment(start, seg.Stop))
	}
	reader.AdvanceToEOL()
	return node, parser.NoChildren
}

// hasClosingLine reports whether a later line ends with "$$" (looked ahead
// without consuming anything).
func hasClosingLine(reader text.Reader) bool {
	l, s := reader.Position()
	defer reader.SetPosition(l, s)
	reader.AdvanceLine()
	for {
		line, _ := reader.PeekLine()
		if line == nil {
			return false
		}
		if bytes.HasSuffix(bytes.TrimRight(line, " \t\r\n"), []byte("$$")) {
			return true
		}
		reader.AdvanceLine()
	}
}

func (mathBlockParser) Continue(node ast.Node, reader text.Reader, pc parser.Context) parser.State {
	n := node.(*mathBlock)
	if n.closed {
		return parser.Close
	}
	line, seg := reader.PeekLine()
	if line == nil {
		return parser.Close
	}
	trimmed := bytes.TrimRight(line, " \t\r\n")
	if bytes.HasSuffix(trimmed, []byte("$$")) {
		body := len(trimmed) - 2
		if len(bytes.TrimSpace(trimmed[:body])) != 0 {
			n.Lines().Append(text.NewSegment(seg.Start, seg.Start+body))
		}
		n.closed = true
		reader.AdvanceToEOL()
		return parser.Close
	}
	n.Lines().Append(seg)
	reader.AdvanceToEOL()
	return parser.Continue | parser.NoChildren
}

func (mathBlockParser) Close(node ast.Node, reader text.Reader, pc parser.Context) {}
func (mathBlockParser) CanInterruptParagraph() bool                                { return true }
func (mathBlockParser) CanAcceptIndentedLine() bool                                { return false }

type mathRenderer struct{}

func (mathRenderer) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(KindMathInline, func(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		n := node.(*mathInline)
		cls := "mdv-math"
		if n.display {
			cls += " is-display"
		}
		_, _ = w.WriteString(`<span class="` + cls + `">`)
		_, _ = w.WriteString(html.EscapeString(string(n.source)))
		_, _ = w.WriteString(`</span>`)
		return ast.WalkSkipChildren, nil
	})
	reg.Register(KindMathBlock, func(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		var buf bytes.Buffer
		lines := node.Lines()
		for i := 0; i < lines.Len(); i++ {
			seg := lines.At(i)
			buf.Write(seg.Value(source))
		}
		writeDisplayMath(w, bytes.TrimSpace(buf.Bytes()), lineAttribute(node))
		return ast.WalkSkipChildren, nil
	})
}

func writeDisplayMath(w util.BufWriter, tex []byte, lineAttr string) {
	_, _ = w.WriteString(`<div class="mdv-math is-display"` + lineAttr + `>`)
	_, _ = w.WriteString(html.EscapeString(string(tex)))
	_, _ = w.WriteString("</div>\n")
}
