package anki

import (
	"fmt"
	"html"
	"regexp"
	"strconv"
	"strings"
)

// A port of Anki's card templates (rslib/src/template.rs and
// template_filters.rs): {{Field}}, {{filter:Field}}, {{#Field}}…{{/Field}},
// {{^Field}}…{{/Field}}, {{FrontSide}} and comments, with the legacy
// {{=<% %>=}} syntax.

type tmplNodeKind int

const (
	tnText tmplNodeKind = iota
	tnComment
	tnReplacement
	tnConditional
	tnNegated
)

type tmplNode struct {
	kind     tmplNodeKind
	text     string // text, comment, or the key of a replacement or conditional
	filters  []string
	children []tmplNode
}

// TemplateError is a template Anki would refuse to render.
type TemplateError struct{ Msg string }

func (e *TemplateError) Error() string { return "anki: template: " + e.Msg }

type tmplTokenKind int

const (
	ttText tmplTokenKind = iota
	ttComment
	ttReplacement
	ttOpen
	ttOpenNegated
	ttClose
)

type tmplToken struct {
	kind tmplTokenKind
	text string
}

func tokenizeTemplate(t string) []tmplToken {
	start, end := "{{", "}}"
	if trimmed := strings.TrimLeft(t, " \t\r\n"); strings.HasPrefix(trimmed, "{{=<% %>=}}") {
		t = strings.TrimPrefix(trimmed, "{{=<% %>=}}")
		start, end = "<%", "%>"
	}
	var toks []tmplToken
	text := 0 // start of the pending text
	for i := 0; i < len(t); {
		rest := t[i:]
		if strings.HasPrefix(rest, start) {
			if j := strings.Index(rest[len(start):], end); j >= 0 {
				if i > text {
					toks = append(toks, tmplToken{kind: ttText, text: t[text:i]})
				}
				toks = append(toks, classifyHandle(rest[len(start):len(start)+j]))
				i += len(start) + j + len(end)
				text = i
				continue
			}
		}
		if strings.HasPrefix(rest, "<!--") {
			if j := strings.Index(rest[4:], "-->"); j >= 0 {
				if i > text {
					toks = append(toks, tmplToken{kind: ttText, text: t[text:i]})
				}
				toks = append(toks, tmplToken{kind: ttComment, text: rest[4 : 4+j]})
				i += 4 + j + 3
				text = i
				continue
			}
		}
		i++
	}
	if text < len(t) {
		toks = append(toks, tmplToken{kind: ttText, text: t[text:]})
	}
	return toks
}

func classifyHandle(s string) tmplToken {
	s = strings.TrimSpace(strings.TrimLeft(s, "{"))
	if len(s) < 2 {
		return tmplToken{kind: ttReplacement, text: s}
	}
	switch s[0] {
	case '#':
		return tmplToken{kind: ttOpen, text: strings.TrimLeft(s[1:], " \t\r\n")}
	case '/':
		return tmplToken{kind: ttClose, text: strings.TrimLeft(s[1:], " \t\r\n")}
	case '^':
		return tmplToken{kind: ttOpenNegated, text: strings.TrimLeft(s[1:], " \t\r\n")}
	}
	return tmplToken{kind: ttReplacement, text: s}
}

func parseTemplate(t string) ([]tmplNode, error) {
	toks := tokenizeTemplate(t)
	nodes, rest, err := parseNodes(toks, "")
	if err != nil {
		return nil, err
	}
	if len(rest) > 0 {
		return nil, &TemplateError{fmt.Sprintf("found {{/%s}} without an opening tag", rest[0].text)}
	}
	return nodes, nil
}

func parseNodes(toks []tmplToken, open string) ([]tmplNode, []tmplToken, error) {
	var nodes []tmplNode
	for len(toks) > 0 {
		tok := toks[0]
		toks = toks[1:]
		switch tok.kind {
		case ttText:
			nodes = append(nodes, tmplNode{kind: tnText, text: tok.text})
		case ttComment:
			nodes = append(nodes, tmplNode{kind: tnComment, text: tok.text})
		case ttReplacement:
			// "filter2:filter1:Field": the key is last, the filters apply
			// from the innermost, written nearest to it.
			parts := strings.Split(tok.text, ":")
			n := tmplNode{kind: tnReplacement, text: parts[len(parts)-1]}
			for i := len(parts) - 2; i >= 0; i-- {
				n.filters = append(n.filters, parts[i])
			}
			nodes = append(nodes, n)
		case ttOpen, ttOpenNegated:
			children, rest, err := parseNodes(toks, tok.text)
			if err != nil {
				return nil, nil, err
			}
			kind := tnConditional
			if tok.kind == ttOpenNegated {
				kind = tnNegated
			}
			nodes = append(nodes, tmplNode{kind: kind, text: tok.text, children: children})
			toks = rest
		case ttClose:
			if open == tok.text {
				return nodes, toks, nil
			}
			if open != "" {
				return nil, nil, &TemplateError{fmt.Sprintf("found {{/%s}}, but expected {{/%s}}", tok.text, open)}
			}
			return nil, nil, &TemplateError{fmt.Sprintf("found {{/%s}} without an opening tag", tok.text)}
		}
	}
	if open != "" {
		return nil, nil, &TemplateError{fmt.Sprintf("missing {{/%s}}", open)}
	}
	return nodes, nil, nil
}

type renderContext struct {
	fields    map[string]string
	nonempty  map[string]bool
	frontSide string
	answer    bool // rendering the answer side: FrontSide is set
	cardOrd   int
}

func (ctx *renderContext) render(b *strings.Builder, nodes []tmplNode) error {
	for _, n := range nodes {
		switch n.kind {
		case tnText:
			b.WriteString(n.text)
		case tnComment:
			b.WriteString("<!--" + n.text + "-->")
		case tnReplacement:
			if n.text == "FrontSide" {
				b.WriteString(ctx.frontSide)
				continue
			}
			if n.text == "" && len(n.filters) > 0 {
				continue
			}
			text, ok := ctx.fields[n.text]
			if !ok {
				return &TemplateError{fmt.Sprintf("found {{%s}}, but there is no field called %q", n.text, n.text)}
			}
			b.WriteString(ctx.applyFilters(text, n.filters, n.text))
		case tnConditional, tnNegated:
			on, err := ctx.conditional(n.text, n.kind == tnNegated)
			if err != nil {
				return err
			}
			if on {
				if err := ctx.render(b, n.children); err != nil {
					return err
				}
			} else if err := ctx.render(&strings.Builder{}, n.children); err != nil {
				return err // still report errors inside
			}
		}
	}
	return nil
}

func isClozeConditional(key string) bool {
	if !strings.HasPrefix(key, "c") {
		return false
	}
	_, err := strconv.ParseUint(key[1:], 10, 32)
	return err == nil
}

func (ctx *renderContext) conditional(key string, negated bool) (bool, error) {
	if ctx.nonempty[key] {
		return !negated, nil
	}
	if _, ok := ctx.fields[key]; ok || isClozeConditional(key) {
		return negated, nil
	}
	prefix := "#"
	if negated {
		prefix = "^"
	}
	return false, &TemplateError{fmt.Sprintf("found {{%s%s}}, but there is no field called %q", prefix, key, key)}
}

var typeModifiers = []string{"cloze", "nc", "ci"}

func typeFilter(field string, modifiers []string) string {
	var prefix strings.Builder
	for _, m := range typeModifiers {
		for _, given := range modifiers {
			if given == m {
				prefix.WriteString(m + ":")
				break
			}
		}
	}
	return "[[type:" + prefix.String() + field + "]]"
}

func (ctx *renderContext) applyFilters(text string, filters []string, field string) string {
	// An outermost type: folds the modifiers before it into the
	// placeholder and ignores the rest.
	if len(filters) > 0 && filters[len(filters)-1] == "type" {
		return typeFilter(field, filters[:len(filters)-1])
	}
	for _, f := range filters {
		text = ctx.applyFilter(f, text, field)
	}
	return text
}

var furiganaRE = regexp.MustCompile(` ?([^ >]+?)\[(.+?)\]`)

func rubyReplace(text string, fn func(base, ruby string) string) string {
	text = strings.ReplaceAll(text, "&nbsp;", " ")
	return furiganaRE.ReplaceAllStringFunc(text, func(m string) string {
		sub := furiganaRE.FindStringSubmatch(m)
		if strings.HasPrefix(sub[2], "sound:") {
			return m
		}
		return fn(sub[1], sub[2])
	})
}

func (ctx *renderContext) applyFilter(name, text, field string) string {
	switch name {
	case "text":
		return StripHTML(text)
	case "furigana":
		return rubyReplace(text, func(base, ruby string) string {
			return "<ruby><rb>" + base + "</rb><rt>" + ruby + "</rt></ruby>"
		})
	case "kanji":
		return rubyReplace(text, func(base, _ string) string { return base })
	case "kana":
		return rubyReplace(text, func(_, ruby string) string { return ruby })
	case "type":
		return typeFilter(field, nil)
	case "type-cloze":
		return typeFilter(field, []string{"cloze"})
	case "type-nc":
		return typeFilter(field, []string{"nc"})
	case "hint":
		if strings.TrimSpace(text) == "" {
			return text
		}
		return `<div class="hint" data-field="` + field + `">` + text + `</div>`
	case "cloze":
		return stripHTMLInsideMathJax(RevealCloze(text, ctx.cardOrd+1, !ctx.answer))
	case "cloze-only":
		return revealClozeOnly(text, ctx.cardOrd+1, !ctx.answer)
	case "":
		return text
	}
	if opts, ok := strings.CutPrefix(name, "tts "); ok {
		return "[anki:tts lang=" + opts + "]" + text + "[/anki:tts]"
	}
	return text // unknown filters, as add-ons' own, are ignored
}

// RenderInput is what a card is rendered from.
type RenderInput struct {
	QFmt, AFmt string
	// Fields maps the note's field names to their values, and the special
	// fields (Tags, Type, Deck, Subdeck, Card, CardFlag, CardID) to
	// theirs; see Collection.FieldMap.
	Fields  map[string]string
	CardOrd int // the template's ord, or the cloze number less one
}

// Render renders both sides of a card, as Anki's render_card: the answer
// side's {{FrontSide}} is the rendered question.
func Render(in RenderInput) (question, answer string, err error) {
	fields := in.Fields
	cn := "c" + strconv.Itoa(in.CardOrd+1)
	if _, ok := fields[cn]; !ok {
		fields = make(map[string]string, len(in.Fields)+1)
		for k, v := range in.Fields {
			fields[k] = v
		}
		fields[cn] = "1"
	}
	ctx := &renderContext{fields: fields, nonempty: map[string]bool{}, cardOrd: in.CardOrd}
	for k, v := range fields {
		if !FieldIsEmpty(v) {
			ctx.nonempty[k] = true
		}
	}
	q, err := parseTemplate(in.QFmt)
	if err != nil {
		return "", "", err
	}
	var qb strings.Builder
	if err := ctx.render(&qb, q); err != nil {
		return "", "", err
	}
	a, err := parseTemplate(in.AFmt)
	if err != nil {
		return qb.String(), "", err
	}
	ctx.answer = true
	ctx.frontSide = qb.String()
	var ab strings.Builder
	if err := ctx.render(&ab, a); err != nil {
		return qb.String(), "", err
	}
	return qb.String(), ab.String(), nil
}

// FieldMap returns the fields a card's templates see: the note's, and the
// special fields Anki adds where no note field has their name.
func (c *Collection) FieldMap(note Note, card Card) map[string]string {
	m := map[string]string{}
	nt := c.Notetype(note.NotetypeID)
	if nt == nil {
		return m
	}
	for i, f := range nt.Fields {
		if i < len(note.Fields) {
			m[f.Name] = note.Fields[i]
		} else {
			m[f.Name] = ""
		}
	}
	deck := "(Deck)"
	if d := c.Deck(card.DeckID); d != nil {
		deck = d.Name
	}
	sub := deck
	if i := strings.LastIndex(deck, "::"); i >= 0 {
		sub = deck[i+2:]
	}
	special := map[string]string{
		"Tags":     strings.Join(note.Tags, " "),
		"Type":     nt.Name,
		"Deck":     deck,
		"Subdeck":  sub,
		"CardFlag": "flag" + strconv.Itoa(card.Flags&7),
		"CardID":   strconv.FormatInt(card.ID, 10),
	}
	if t := nt.templateFor(card); t != nil {
		special["Card"] = t.Name
	}
	for k, v := range special {
		if _, ok := m[k]; !ok {
			m[k] = v
		}
	}
	return m
}

// templateFor returns the template a card uses: a cloze note type's only
// template, or the one of the card's ord.
func (nt *Notetype) templateFor(card Card) *Template {
	if len(nt.Templates) == 0 {
		return nil
	}
	if nt.Kind == KindCloze {
		return &nt.Templates[0]
	}
	for i := range nt.Templates {
		if nt.Templates[i].Ord == card.Ord {
			return &nt.Templates[i]
		}
	}
	return nil
}

// RenderCard renders a card of the collection, returning its question and
// answer as HTML, and its note type's CSS.
func (c *Collection) RenderCard(note Note, card Card) (question, answer, css string, err error) {
	nt := c.Notetype(note.NotetypeID)
	if nt == nil {
		return "", "", "", fmt.Errorf("anki: note %d has no note type", note.ID)
	}
	t := nt.templateFor(card)
	if t == nil {
		return "", "", nt.CSS, fmt.Errorf("anki: note type %q has no template %d", nt.Name, card.Ord)
	}
	q, a, err := Render(RenderInput{QFmt: t.QFmt, AFmt: t.AFmt, Fields: c.FieldMap(note, card), CardOrd: card.Ord})
	return q, a, nt.CSS, err
}

var typeAnswerRE = regexp.MustCompile(`\[\[type:([^]]+)\]\]`)

// ResolveTypeAnswers replaces the [[type:Field]] placeholders a rendered
// side holds, which ask the user to type the answer: the question loses
// them, and the answer shows what was to be typed, as Anki's reviewer does
// when nothing was typed.
func ResolveTypeAnswers(side string, fields map[string]string, cardOrd int, answer bool) string {
	if !strings.Contains(side, "[[type:") {
		return side
	}
	return typeAnswerRE.ReplaceAllStringFunc(side, func(m string) string {
		if !answer {
			return ""
		}
		spec := typeAnswerRE.FindStringSubmatch(m)[1]
		cloze := false
		for {
			mod, rest, ok := strings.Cut(spec, ":")
			if !ok || (mod != "cloze" && mod != "nc" && mod != "ci") {
				break
			}
			cloze = cloze || mod == "cloze"
			spec = rest
		}
		text := fields[spec]
		if cloze {
			text = revealClozeOnly(text, cardOrd+1, false)
		}
		return `<div class="typed-answer">` + html.EscapeString(StripHTML(text)) + `</div>`
	})
}

// ReviewSides renders a card for review: as RenderCard, with the type
// placeholders resolved.
func (c *Collection) ReviewSides(note Note, card Card) (question, answer, css string, err error) {
	q, a, css, err := c.RenderCard(note, card)
	if err != nil {
		return q, a, css, err
	}
	fields := c.FieldMap(note, card)
	return ResolveTypeAnswers(q, fields, card.Ord, false), ResolveTypeAnswers(a, fields, card.Ord, true), css, nil
}
