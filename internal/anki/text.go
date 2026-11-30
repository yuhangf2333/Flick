package anki

import (
	"html"
	"regexp"
	"strings"
)

// Ports of the helpers in Anki's rslib/src/text.rs.

var (
	htmlRE        = regexp.MustCompile(`(?si)(<!--.*?-->)|(<style.*?>.*?</style>)|(<script.*?>.*?</script>)|(<.*?>)`)
	soundRE       = regexp.MustCompile(`\[sound:([^]]+)\]`)
	typeTagRE     = regexp.MustCompile(`\[\[type:[^]]+\]\]`)
	spacersRE     = regexp.MustCompile(`(?i)<br\s*/?>|<div>|\n`)
	fieldEmptyRE  = regexp.MustCompile(`(?si)^(?:[[:space:]]|</?(?:br|div) ?/?>)*$`)
	mediaSrcRE    = regexp.MustCompile(`(?si)<\b(?:img|audio|video|object|source)\b(?:[^>]|"[^"]+?"|'[^']+?')+?\b(?:src|data)\b=(?:"([^"]+?)"[^>]*>|'([^']+?)'[^>]*>|([^ >]+?)(?: [^>]*>|>))`)
	remoteNameRE  = regexp.MustCompile(`(?i)^https?://`)
	mathjaxInside = regexp.MustCompile(`(?si)(\\[(\[])(.*?)(\\[)\]])`)
)

// StripHTML removes tags, comments, styles and scripts, and decodes
// entities, as Anki's strip_html.
func StripHTML(s string) string {
	return decodeEntities(htmlRE.ReplaceAllString(s, ""))
}

func stripHTMLPreservingEntities(s string) string { return htmlRE.ReplaceAllString(s, "") }

func decodeEntities(s string) string {
	if !strings.Contains(s, "&") {
		return s
	}
	return strings.ReplaceAll(html.UnescapeString(s), " ", " ")
}

// TextLine reduces a field to one line of plain text, as Anki's browser
// shows it: line breaks become spaces, sound and type tags go.
func TextLine(s string) string {
	s = spacersRE.ReplaceAllString(s, " ")
	s = typeTagRE.ReplaceAllString(s, "")
	s = soundRE.ReplaceAllString(s, "")
	return strings.TrimSpace(StripHTML(s))
}

// FieldIsEmpty reports whether a field holds only whitespace and empty
// <br> and <div> tags.
func FieldIsEmpty(s string) bool { return fieldEmptyRE.MatchString(s) }

// MediaRefs returns the names of the local media files a field or a
// rendered card refers to: [sound:…] tags and the sources of <img> and
// other media elements.
func MediaRefs(s string) []string {
	var out []string
	seen := map[string]bool{}
	add := func(name string) {
		name = decodeEntities(name)
		if name == "" || remoteNameRE.MatchString(name) || strings.HasPrefix(name, "data:") || seen[name] {
			return
		}
		seen[name] = true
		out = append(out, name)
	}
	for _, m := range mediaSrcRE.FindAllStringSubmatch(s, -1) {
		add(m[1] + m[2] + m[3])
	}
	for _, m := range soundRE.FindAllStringSubmatch(s, -1) {
		add(m[1])
	}
	return out
}

// stripHTMLInsideMathJax removes HTML inside MathJax's \( \) and \[ \].
func stripHTMLInsideMathJax(s string) string {
	if !strings.Contains(s, `\(`) && !strings.Contains(s, `\[`) {
		return s
	}
	return mathjaxInside.ReplaceAllStringFunc(s, func(m string) string {
		sub := mathjaxInside.FindStringSubmatch(m)
		return sub[1] + StripHTML(sub[2]) + sub[3]
	})
}
