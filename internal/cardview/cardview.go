// Package cardview turns the HTML of a rendered Anki card into blocks that
// native UI can draw: paragraphs of styled text, pictures, sounds and
// rules. It understands what cards of words are made of (line breaks,
// bold and colored text, lists, tables, ruby, clozes, images and
// [sound:…] tags), not CSS layout.
package cardview

import (
	"regexp"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// BlockKind is what a block shows.
type BlockKind int

const (
	Paragraph BlockKind = iota
	Image
	Sound
	Rule // a horizontal line, as <hr id=answer> between the sides
)

// Block is a block of a card, drawn one under another.
type Block struct {
	Kind  BlockKind
	Spans []Span  // Paragraph
	Scale float32 // Paragraph: the size relative to the card's text, as headings are larger
	Src   string  // Image and Sound: the media file's name
}

// Span is a run of text of one style within a paragraph.
type Span struct {
	Text          string
	Bold          bool
	Italic        bool
	Underline     bool
	Strikethrough bool
	Small         bool   // ruby readings, <small>, <sub>, <sup>
	Muted         bool   // hints
	Cloze         bool   // a cloze deletion being asked or revealed
	Color         string // a CSS color, as "#c00" or "red", or ""
}

// Text returns the paragraph's text, without its styles.
func (b Block) Text() string {
	var s strings.Builder
	for _, sp := range b.Spans {
		s.WriteString(sp.Text)
	}
	return s.String()
}

var (
	soundTagRE = regexp.MustCompile(`\[sound:([^]]+)\]`)
	ttsTagRE   = regexp.MustCompile(`(?s)\[anki:tts[^]]*\](.*?)\[/anki:tts\]`)
	playTagRE  = regexp.MustCompile(`\[anki:play:[qa]:\d+\]`)
	spaceRE    = regexp.MustCompile(`[ \t\r\n\f]+`)
	colorRE    = regexp.MustCompile(`(?i)(?:^|;)\s*color\s*:\s*([^;]+)`)
	displayRE  = regexp.MustCompile(`(?i)(?:^|;)\s*display\s*:\s*none`)
	weightRE   = regexp.MustCompile(`(?i)(?:^|;)\s*font-weight\s*:\s*(bold|[6-9]00)`)
	italicRE   = regexp.MustCompile(`(?i)(?:^|;)\s*font-style\s*:\s*italic`)
	underRE    = regexp.MustCompile(`(?i)(?:^|;)\s*text-decoration[a-z-]*\s*:[^;]*underline`)
)

// Parse reads a rendered side of a card.
func Parse(src string) []Block {
	// Sounds become elements, so that they keep their place; text to
	// speech keeps its text.
	src = ttsTagRE.ReplaceAllString(src, "$1")
	src = playTagRE.ReplaceAllString(src, "")
	src = soundTagRE.ReplaceAllStringFunc(src, func(m string) string {
		name := soundTagRE.FindStringSubmatch(m)[1]
		return `<anki-sound src="` + html.EscapeString(name) + `"></anki-sound>`
	})
	nodes, err := html.ParseFragment(strings.NewReader(src), &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div})
	if err != nil {
		return []Block{{Kind: Paragraph, Scale: 1, Spans: []Span{{Text: src}}}}
	}
	p := &parser{scale: 1}
	for _, n := range nodes {
		p.walk(n, Span{})
	}
	p.flush()
	return p.blocks
}

type parser struct {
	blocks []Block
	spans  []Span
	scale  float32
}

// flush ends the paragraph being built, dropping it if it is blank.
func (p *parser) flush() {
	// Collapse whitespace as HTML does: runs become one space, and none
	// starts or ends a paragraph.
	var out []Span
	lastSpace := true
	for _, s := range p.spans {
		t := spaceRE.ReplaceAllString(s.Text, " ")
		if lastSpace {
			t = strings.TrimLeft(t, " ")
		}
		if t == "" {
			continue
		}
		lastSpace = strings.HasSuffix(t, " ")
		s.Text = t
		out = append(out, s)
	}
	for len(out) > 0 {
		last := &out[len(out)-1]
		last.Text = strings.TrimRight(last.Text, " ")
		if last.Text != "" {
			break
		}
		out = out[:len(out)-1]
	}
	// Non-breaking spaces stay as written, but as plain spaces.
	for i := range out {
		out[i].Text = strings.ReplaceAll(out[i].Text, " ", " ")
	}
	if len(out) > 0 {
		p.blocks = append(p.blocks, Block{Kind: Paragraph, Spans: out, Scale: p.scale})
	}
	p.spans = nil
}

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if strings.EqualFold(a.Key, key) {
			return a.Val
		}
	}
	return ""
}

func hasClass(n *html.Node, class string) bool {
	for _, c := range strings.Fields(attr(n, "class")) {
		if c == class {
			return true
		}
	}
	return false
}

var blockElements = map[atom.Atom]bool{
	atom.Div: true, atom.P: true, atom.Li: true, atom.Ul: true, atom.Ol: true,
	atom.Table: true, atom.Tr: true, atom.Blockquote: true, atom.Section: true,
	atom.Article: true, atom.Header: true, atom.Footer: true, atom.Center: true,
	atom.Dl: true, atom.Dt: true, atom.Dd: true, atom.Pre: true, atom.Figure: true,
	atom.Figcaption: true, atom.Main: true, atom.Aside: true, atom.Nav: true,
	atom.Address: true, atom.Details: true, atom.Summary: true,
}

var headingScale = map[atom.Atom]float32{
	atom.H1: 1.6, atom.H2: 1.4, atom.H3: 1.25, atom.H4: 1.1, atom.H5: 1, atom.H6: 0.9,
}

func (p *parser) walk(n *html.Node, style Span) {
	switch n.Type {
	case html.TextNode:
		if n.Data != "" {
			s := style
			s.Text = n.Data
			p.spans = append(p.spans, s)
		}
		return
	case html.ElementNode:
	case html.DocumentNode:
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			p.walk(c, style)
		}
		return
	default:
		return // comments, doctypes
	}

	css := attr(n, "style")
	if displayRE.MatchString(css) || hasAttr(n, "hidden") {
		return
	}
	switch n.DataAtom {
	case atom.Script, atom.Style, atom.Head, atom.Template, atom.Noscript, atom.Input, atom.Button, atom.Select, atom.Textarea:
		return
	case atom.Br:
		p.flush()
		return
	case atom.Hr:
		p.flush()
		p.blocks = append(p.blocks, Block{Kind: Rule})
		return
	case atom.Img:
		if src := attr(n, "src"); src != "" {
			p.flush()
			p.blocks = append(p.blocks, Block{Kind: Image, Src: html.UnescapeString(src)})
		}
		return
	case atom.Audio, atom.Video, atom.Source:
		if src := attr(n, "src"); src != "" {
			p.flush()
			p.blocks = append(p.blocks, Block{Kind: Sound, Src: html.UnescapeString(src)})
		}
		if n.DataAtom == atom.Source {
			return
		}
	case atom.Rt, atom.Rp:
		if n.DataAtom == atom.Rp {
			return // the fallback parentheses: readings get their own
		}
		s := style
		s.Small, s.Muted = true, true
		var b strings.Builder
		text(n, &b)
		if t := strings.TrimSpace(b.String()); t != "" {
			s.Text = "(" + t + ")"
			p.spans = append(p.spans, s)
		}
		return
	}
	if n.Type == html.ElementNode && n.Data == "anki-sound" {
		p.flush()
		p.blocks = append(p.blocks, Block{Kind: Sound, Src: attr(n, "src")})
		return
	}

	// Inline styles.
	switch n.DataAtom {
	case atom.B, atom.Strong, atom.Th:
		style.Bold = true
	case atom.I, atom.Em, atom.Cite, atom.Var:
		style.Italic = true
	case atom.U, atom.Ins:
		style.Underline = true
	case atom.S, atom.Strike, atom.Del:
		style.Strikethrough = true
	case atom.Small, atom.Sub, atom.Sup:
		style.Small = true
	case atom.Font:
		if c := attr(n, "color"); c != "" {
			style.Color = c
		}
	}
	if m := colorRE.FindStringSubmatch(css); m != nil {
		style.Color = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(m[1]), "!important"))
	}
	if weightRE.MatchString(css) {
		style.Bold = true
	}
	if italicRE.MatchString(css) {
		style.Italic = true
	}
	if underRE.MatchString(css) {
		style.Underline = true
	}
	if hasClass(n, "cloze") {
		style.Cloze, style.Bold = true, true
	}
	if hasClass(n, "hint") {
		style.Muted = true
	}

	block := blockElements[n.DataAtom]
	scale, heading := headingScale[n.DataAtom]
	if block || heading {
		p.flush()
	}
	if heading {
		style.Bold = true
		prev := p.scale
		p.scale = scale
		defer func() { p.scale = prev }()
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if n.DataAtom == atom.Tr && c.PrevSibling != nil && (c.DataAtom == atom.Td || c.DataAtom == atom.Th) {
			p.spans = append(p.spans, Span{Text: " "}) // cells of a row, an em space apart
		}
		p.walk(c, style)
	}
	if block || heading {
		p.flush()
	}
}

func hasAttr(n *html.Node, key string) bool {
	for _, a := range n.Attr {
		if strings.EqualFold(a.Key, key) {
			return true
		}
	}
	return false
}

func text(n *html.Node, b *strings.Builder) {
	if n.Type == html.TextNode {
		b.WriteString(n.Data)
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		text(c, b)
	}
}

// PlainText joins the text of the paragraphs, one per line.
func PlainText(blocks []Block) string {
	var lines []string
	for _, b := range blocks {
		if b.Kind == Paragraph {
			lines = append(lines, b.Text())
		}
	}
	return strings.Join(lines, "\n")
}
