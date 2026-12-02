package markdown

import (
	"strings"
	"testing"
)

func TestMath(t *testing.T) {
	tests := []struct {
		name, src string
		want      []string
		not       []string
	}{
		{"inline", "Euler $e^{i\\pi}+1=0$ here.", []string{`Euler <span class="mdv-math">e^{i\pi}+1=0</span> here.`}, nil},
		{"markdown inside is not parsed", "$a_1 *b* a_2$", []string{`<span class="mdv-math">a_1 *b* a_2</span>`}, []string{"<em>"}},
		{"escaped html", "$a<b>c$", []string{`<span class="mdv-math">a&lt;b&gt;c</span>`}, nil},
		{"prices", "It costs $5 and $10.", []string{"It costs $5 and $10."}, []string{"mdv-math"}},
		{"digit after closing", "$x$1", nil, []string{"mdv-math"}},
		{"space inside", "$ x $", nil, []string{"mdv-math"}},
		{"escaped dollar", `\$x$ and $y\$z$`, []string{`$x`, `<span class="mdv-math">y\$z</span>`}, nil},
		{"inline display", "see $$\\sum x$$ ok", []string{`see <span class="mdv-math is-display">\sum x</span> ok`}, nil},
		{"code span wins", "`$x$`", []string{"<code>$x$</code>"}, []string{"mdv-math"}},
		{"block", "text\n\n$$\n\\int_0^1 x\\,dx\n= \\frac12\n$$\n\nafter", []string{
			"<div class=\"mdv-math is-display\" data-line=\"3\">\\int_0^1 x\\,dx\n= \\frac12</div>", `<p data-line="8">after</p>`}, nil},
		{"block one line", "$$ x^2 $$\n", []string{`<div class="mdv-math is-display" data-line="1">x^2</div>`}, nil},
		{"block content on fence lines", "$$a\nb$$\n", []string{"<div class=\"mdv-math is-display\" data-line=\"1\">a\nb</div>"}, nil},
		{"block interrupts paragraph", "intro\n$$\nx\n$$\n", []string{`<p data-line="1">intro</p>`, `<div class="mdv-math is-display" data-line="2">x</div>`}, nil},
		{"stray $$ stays text", "$$\nno closing\n\nmore", []string{"<p data-line=\"1\">$$\nno closing</p>"}, []string{"mdv-math"}},
		{"in blockquote", "> $$\n> x\n> $$\n", []string{`<blockquote data-line="1"><div class="mdv-math is-display">x</div>`}, nil},
		{"fence", "```math\na+b\n```\n", []string{`<div class="mdv-math is-display" data-line="1">a+b</div>`}, []string{"mdv-code"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Render([]byte(tt.src), "").HTML
			for _, w := range tt.want {
				if !strings.Contains(got, w) {
					t.Errorf("want %q in\n%s", w, got)
				}
			}
			for _, n := range tt.not {
				if strings.Contains(got, n) {
					t.Errorf("unexpected %q in\n%s", n, got)
				}
			}
		})
	}
}

func TestMathHeading(t *testing.T) {
	r := Render([]byte("# Area $\\pi r^2$\n"), "")
	if len(r.Headings) != 1 || r.Headings[0].Text != `Area \pi r^2` {
		t.Fatalf("headings: %+v", r.Headings)
	}
}
