package cardview

import (
	"strings"
	"testing"
)

func describe(blocks []Block) string {
	var out []string
	for _, b := range blocks {
		switch b.Kind {
		case Paragraph:
			var parts []string
			for _, s := range b.Spans {
				t := s.Text
				if s.Bold {
					t = "*" + t + "*"
				}
				if s.Cloze {
					t = "[" + t + "]"
				}
				if s.Small {
					t = "_" + t
				}
				if s.Color != "" {
					t += "{" + s.Color + "}"
				}
				parts = append(parts, t)
			}
			out = append(out, "P:"+strings.Join(parts, "|"))
		case Image:
			out = append(out, "IMG:"+b.Src)
		case Sound:
			out = append(out, "SND:"+b.Src)
		case Rule:
			out = append(out, "HR")
		}
	}
	return strings.Join(out, "\n")
}

func TestParse(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"apple\n\n<hr id=answer>\n\n苹果<br><b>n.</b> 一种水果 <img src=\"apple.png\">[sound:apple.mp3]",
			"P:apple\nHR\nP:苹果\nP:*n.*| 一种水果\nIMG:apple.png\nSND:apple.mp3"},
		{`The <span class="cloze" data-cloze="quick" data-ordinal="1">[...]</span>   brown`,
			"P:The |[*[...]*]| brown"},
		{`<ruby><rb>食</rb><rt>た</rt></ruby>べる`, "P:食|_(た)|べる"},
		{`<div><font color="#c00">red</font></div><div style="display:none">hidden</div><p style="color: blue !important">blue</p>`,
			"P:red{#c00}\nP:blue{blue}"},
		{`<style>.card{}</style><script>x()</script>  <div>  </div><br>`, ""},
		{`<table><tr><td>a</td><td>b</td></tr></table>`, "P:a| |b"},
		{`[anki:tts lang=en_US]hello[/anki:tts]`, "P:hello"},
		{`a&nbsp;&nbsp;b &amp; c`, "P:a  b & c"},
	} {
		if got := describe(Parse(tc.in)); got != tc.want {
			t.Errorf("Parse(%q):\n got %q\nwant %q", tc.in, got, tc.want)
		}
	}
}
