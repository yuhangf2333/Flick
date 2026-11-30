package anki

import (
	"fmt"
	"html"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// A port of Anki's rslib/src/cloze.rs: {{c1::text::hint}} deletions, which
// may nest and may share a number, as {{c1,2::text}}, and which MathJax's
// \( \) and \[ \] may contain.

type clozeTokenKind int

const (
	tokOpenCloze clozeTokenKind = iota
	tokText
	tokCloseCloze
)

type clozeToken struct {
	kind clozeTokenKind
	ords []int
	text string
}

// openCloze matches "{{c1::" or "{{c1,2::" at the start of s, returning its
// length and numbers.
func openCloze(s string) (int, []int, bool) {
	if !strings.HasPrefix(s, "{{c") {
		return 0, nil, false
	}
	i := 3
	for i < len(s) && (s[i] >= '0' && s[i] <= '9' || s[i] == ',') {
		i++
	}
	set := map[int]bool{}
	for _, part := range strings.Split(s[3:i], ",") {
		if n, err := strconv.ParseUint(part, 10, 16); err == nil {
			set[int(n)] = true
		}
	}
	if len(set) == 0 || !strings.HasPrefix(s[i:], "::") {
		return 0, nil, false
	}
	ords := make([]int, 0, len(set))
	for n := range set {
		ords = append(ords, n)
	}
	sort.Ints(ords)
	return i + 2, ords, true
}

// mathJaxState tracks the MathJax expression the text is in: there, "}}"
// closes only a cloze opened in the same expression.
type mathJaxState struct {
	inside  bool
	closing string
	id      int
	nextID  int
	regions []int // for each open cloze, the expression it opened in, or -1
}

func (m *mathJaxState) region() int {
	if m.inside {
		return m.id
	}
	return -1
}

func (m *mathJaxState) canCloseCloze() bool {
	if !m.inside {
		return true
	}
	return len(m.regions) > 0 && m.regions[len(m.regions)-1] == m.id
}

func (m *mathJaxState) consumeDelimiter(s string) int {
	if !m.inside {
		for _, d := range [][2]string{{`\(`, `\)`}, {`\[`, `\]`}} {
			// An unterminated delimiter is plain text, so that it can't
			// swallow the cloze's closing marker.
			if strings.HasPrefix(s, d[0]) && strings.Contains(s[len(d[0]):], d[1]) {
				m.inside, m.closing, m.id = true, d[1], m.nextID
				m.nextID++
				return len(d[0])
			}
		}
		return 0
	}
	if strings.HasPrefix(s, m.closing) {
		m.inside = false
		return len(m.closing)
	}
	return 0
}

func tokenizeClozes(text string) []clozeToken {
	var toks []clozeToken
	var st mathJaxState
	for len(text) > 0 {
		if n, ords, ok := openCloze(text); ok {
			st.regions = append(st.regions, st.region())
			toks = append(toks, clozeToken{kind: tokOpenCloze, ords: ords})
			text = text[n:]
			continue
		}
		if st.canCloseCloze() && strings.HasPrefix(text, "}}") {
			if len(st.regions) > 0 {
				st.regions = st.regions[:len(st.regions)-1]
			}
			toks = append(toks, clozeToken{kind: tokCloseCloze})
			text = text[2:]
			continue
		}
		i := 0
		for i < len(text) {
			rest := text[i:]
			if _, _, ok := openCloze(rest); ok || (st.canCloseCloze() && strings.HasPrefix(rest, "}}")) {
				break
			}
			if n := st.consumeDelimiter(rest); n > 0 {
				i += n
			} else {
				_, n := utf8.DecodeRuneInString(rest)
				i += n
			}
		}
		toks = append(toks, clozeToken{kind: tokText, text: text[:i]})
		text = text[i:]
	}
	return toks
}

// clozeNode is text, or a cloze holding nodes of its own.
type clozeNode struct {
	text  string
	cloze *extractedCloze
}

type extractedCloze struct {
	ords    []int
	nodes   []clozeNode
	hint    string
	hasHint bool
}

func (c *extractedCloze) hintText() string {
	if c.hasHint {
		return c.hint
	}
	return "..."
}

func (c *extractedCloze) clozedText() string {
	var b strings.Builder
	for _, n := range c.nodes {
		if n.cloze != nil {
			b.WriteString(n.cloze.clozedText())
		} else {
			b.WriteString(n.text)
		}
	}
	return b.String()
}

func (c *extractedCloze) has(ord int) bool {
	for _, o := range c.ords {
		if o == ord {
			return true
		}
	}
	return false
}

func (c *extractedCloze) imageOcclusion() bool {
	return len(c.nodes) > 0 && c.nodes[0].cloze == nil && strings.HasPrefix(c.nodes[0].text, "image-occlusion:")
}

func parseClozes(text string) []clozeNode {
	var open []*extractedCloze
	var out []clozeNode
	for _, tok := range tokenizeClozes(text) {
		switch tok.kind {
		case tokOpenCloze:
			if len(open) < 10 {
				open = append(open, &extractedCloze{ords: tok.ords})
			}
		case tokText:
			if len(open) == 0 {
				out = append(out, clozeNode{text: tok.text})
				continue
			}
			c := open[len(open)-1]
			t := tok.text
			if !strings.HasPrefix(t, "image-occlusion:") {
				if head, tail, ok := strings.Cut(t, "::"); ok {
					t = head
					c.hint, c.hasHint = tail, true
				}
			}
			c.nodes = append(c.nodes, clozeNode{text: t})
		case tokCloseCloze:
			if len(open) == 0 {
				out = append(out, clozeNode{text: "}}"})
				continue
			}
			c := open[len(open)-1]
			open = open[:len(open)-1]
			if len(open) > 0 {
				parent := open[len(open)-1]
				parent.nodes = append(parent.nodes, clozeNode{cloze: c})
			} else {
				out = append(out, clozeNode{cloze: c})
			}
		}
	}
	return out
}

func ordinalsString(ords []int) string {
	s := make([]string, len(ords))
	for i, o := range ords {
		s[i] = strconv.Itoa(o)
	}
	return strings.Join(s, ",")
}

func revealCloze(c *extractedCloze, ord int, question bool, found *bool, b *strings.Builder) {
	active := c.has(ord)
	*found = *found || active
	if c.imageOcclusion() {
		return // image occlusion draws shapes over a picture; not supported
	}
	children := func(b *strings.Builder) {
		for _, n := range c.nodes {
			if n.cloze != nil {
				revealCloze(n.cloze, ord, question, found, b)
			} else {
				b.WriteString(n.text)
			}
		}
	}
	switch {
	case question && active:
		var inner strings.Builder
		children(&inner)
		fmt.Fprintf(b, `<span class="cloze" data-cloze="%s" data-ordinal="%s">[%s]</span>`,
			html.EscapeString(inner.String()), ordinalsString(c.ords), c.hintText())
	case active:
		fmt.Fprintf(b, `<span class="cloze" data-ordinal="%s">`, ordinalsString(c.ords))
		children(b)
		b.WriteString("</span>")
	default:
		fmt.Fprintf(b, `<span class="cloze-inactive" data-ordinal="%s">`, ordinalsString(c.ords))
		children(b)
		b.WriteString("</span>")
	}
}

// RevealCloze renders text for the card of cloze number ord (from 1): its
// deletions hidden on the question side, shown on the answer side, and the
// other numbers' shown. It returns "" if text has no deletion numbered ord.
func RevealCloze(text string, ord int, question bool) string {
	var b strings.Builder
	found := false
	for _, n := range parseClozes(text) {
		if n.cloze != nil {
			revealCloze(n.cloze, ord, question, &found, &b)
		} else {
			b.WriteString(n.text)
		}
	}
	if !found {
		return ""
	}
	return b.String()
}

// revealClozeOnly returns just the text of the deletions numbered ord.
func revealClozeOnly(text string, ord int, question bool) string {
	var out []string
	var walk func(n clozeNode)
	walk = func(n clozeNode) {
		if n.cloze == nil {
			return
		}
		if n.cloze.has(ord) {
			if question {
				out = append(out, n.cloze.hintText())
			} else {
				out = append(out, n.cloze.clozedText())
			}
		}
		for _, c := range n.cloze.nodes {
			walk(c)
		}
	}
	for _, n := range parseClozes(text) {
		walk(n)
	}
	return strings.Join(out, ", ")
}

// ClozeNumbers returns the cloze numbers a field uses, in order.
func ClozeNumbers(text string) []int {
	set := map[int]bool{}
	var walk func(nodes []clozeNode)
	walk = func(nodes []clozeNode) {
		for _, n := range nodes {
			if n.cloze != nil {
				for _, o := range n.cloze.ords {
					set[o] = true
				}
				walk(n.cloze.nodes)
			}
		}
	}
	walk(parseClozes(text))
	out := make([]int, 0, len(set))
	for n := range set {
		out = append(out, n)
	}
	sort.Ints(out)
	return out
}
