package anki

import (
	"encoding/json"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// testdata comes from tools/gen_fixtures.py, which made a collection with
// Anki 25.09's own library, exported it in both formats and wrote down how
// Anki renders its cards.
type expected struct {
	Decks []string `json:"decks"`
	Notes int      `json:"notes"`
	Cards int      `json:"cards"`
	Media []string `json:"media"`
	Apple struct {
		CardID int64 `json:"card_id"`
		Ivl    int   `json:"ivl"`
		DueIn  int   `json:"due_days_from_today"`
	} `json:"apple"`
	Rendered map[string]struct {
		Q string `json:"q"`
		A string `json:"a"`
	} `json:"rendered"`
}

func loadExpected(t *testing.T) expected {
	t.Helper()
	b, err := os.ReadFile("testdata/sample.json")
	if err != nil {
		t.Fatal(err)
	}
	var e expected
	if err := json.Unmarshal(b, &e); err != nil {
		t.Fatal(err)
	}
	return e
}

var (
	styleRE    = regexp.MustCompile(`(?s)^<style>.*?</style>`)
	ankiPlayRE = regexp.MustCompile(`\[anki:play:[qa]:\d+\]`)
)

func TestPackages(t *testing.T) {
	want := loadExpected(t)
	for _, tc := range []struct {
		file    string
		version int
	}{
		{"testdata/sample.apkg", VersionLatest},
		{"testdata/sample-legacy.apkg", VersionLegacy2},
	} {
		t.Run(tc.file, func(t *testing.T) {
			p, err := OpenFile(tc.file)
			if err != nil {
				t.Fatal(err)
			}
			defer p.Close()
			if p.Version != tc.version {
				t.Errorf("version %d, want %d", p.Version, tc.version)
			}

			var decks []string
			for _, d := range p.Decks {
				if d.Name != "Default" {
					decks = append(decks, d.Name)
				}
			}
			slices.Sort(decks)
			if !slices.Equal(decks, want.Decks) {
				t.Errorf("decks %q, want %q", decks, want.Decks)
			}
			if len(p.Notes) != want.Notes || len(p.Cards) != want.Cards {
				t.Errorf("%d notes and %d cards, want %d and %d", len(p.Notes), len(p.Cards), want.Notes, want.Cards)
			}

			var media []string
			for _, m := range p.Media {
				media = append(media, m.Name)
			}
			slices.Sort(media)
			if !slices.Equal(media, want.Media) {
				t.Errorf("media %q, want %q", media, want.Media)
			}
			png, ok := p.MediaFile("apple.png")
			if !ok {
				t.Fatal("no apple.png")
			}
			data, err := p.ReadMedia(png)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.HasPrefix(string(data), "\x89PNG") {
				t.Errorf("apple.png starts %q", data[:min(8, len(data))])
			}

			notes := map[int64]Note{}
			for _, n := range p.Notes {
				notes[n.ID] = n
			}
			suspended := 0
			for _, c := range p.Cards {
				if c.Queue == QueueSuspended {
					suspended++
				}
				if c.ID != want.Apple.CardID {
					continue
				}
				if c.Type != CardReview || c.Interval != want.Apple.Ivl {
					t.Errorf("apple card: type %d interval %d", c.Type, c.Interval)
				}
				// Anki scheduled the apple card on the collection's creation day.
				wantDue := p.Created.AddDate(0, 0, want.Apple.DueIn)
				due, ok := p.DueAt(c)
				if !ok || !due.Equal(wantDue) {
					t.Errorf("apple card due %v, want %v", due, wantDue)
				}
			}
			if suspended != 1 {
				t.Errorf("%d suspended cards, want 1", suspended)
			}

			rendered := 0
			for _, c := range p.Cards {
				n := notes[c.NoteID]
				nt := p.Notetype(n.NotetypeID)
				first := []rune(n.Fields[0])
				key := nt.Name + "|" + string(first[:min(20, len(first))]) + "|" + strconv.Itoa(c.Ord)
				exp, ok := want.Rendered[key]
				if !ok {
					continue
				}
				rendered++
				q, a, _, err := p.RenderCard(n, c)
				if err != nil {
					t.Errorf("%s: %v", key, err)
					continue
				}
				norm := func(s string) string { return ankiPlayRE.ReplaceAllString(s, "[sound]") }
				wantQ, wantA := norm(styleRE.ReplaceAllString(exp.Q, "")), norm(styleRE.ReplaceAllString(exp.A, ""))
				q, a = soundRE.ReplaceAllString(q, "[sound]"), soundRE.ReplaceAllString(a, "[sound]")
				if q != wantQ {
					t.Errorf("%s question:\n got %q\nwant %q", key, q, wantQ)
				}
				if a != wantA {
					t.Errorf("%s answer:\n got %q\nwant %q", key, a, wantA)
				}
			}
			if rendered != len(want.Rendered) {
				t.Errorf("rendered %d cards, want %d", rendered, len(want.Rendered))
			}
		})
	}
}

func TestCloze(t *testing.T) {
	for _, tc := range []struct {
		text     string
		ord      int
		question bool
		want     string
	}{
		{"{{c1::a}} {{c2::b::hint}}", 2, true, `<span class="cloze-inactive" data-ordinal="1">a</span> <span class="cloze" data-cloze="b" data-ordinal="2">[hint]</span>`},
		{"{{c1::outer {{c2::inner}}}}", 2, false, `<span class="cloze-inactive" data-ordinal="1">outer <span class="cloze" data-ordinal="2">inner</span></span>`},
		{"{{c1,2::shared}}", 2, true, `<span class="cloze" data-cloze="shared" data-ordinal="1,2">[...]</span>`},
		{"no cloze 3 here {{c1::x}}", 3, true, ""},
	} {
		if got := RevealCloze(tc.text, tc.ord, tc.question); got != tc.want {
			t.Errorf("RevealCloze(%q, %d, %v):\n got %q\nwant %q", tc.text, tc.ord, tc.question, got, tc.want)
		}
	}
	// Anki's own tests of clozes and MathJax (cloze.rs), compared without HTML.
	for _, tc := range []struct {
		text     string
		ord      int
		question bool
		want     string
	}{
		{`{{c1:: \( \frac{1}{\sqrt{\pi}} \) }}`, 1, true, "[...]"},
		{`{{c1:: \( \frac{1}{\sqrt{\pi}} \) }}`, 1, false, ` \( \frac{1}{\sqrt{\pi}} \) `},
		{`\(x = {{c1::a}} + {{c2::\frac{1}{2} }}\)`, 1, false, `\(x = a + \frac{1}{2} \)`},
		{`\(x = {{c1::a}} + {{c2::\frac{1}{2} }}\)`, 2, false, `\(x = a + \frac{1}{2} \)`},
	} {
		if got := StripHTML(RevealCloze(tc.text, tc.ord, tc.question)); got != tc.want {
			t.Errorf("RevealCloze(%q, %d, %v) without HTML:\n got %q\nwant %q", tc.text, tc.ord, tc.question, got, tc.want)
		}
	}
	if got := ClozeNumbers("{{c3::a}} {{c1,2::b {{c5::c}}}}"); !slices.Equal(got, []int{1, 2, 3, 5}) {
		t.Errorf("ClozeNumbers = %v", got)
	}
}

func TestTemplates(t *testing.T) {
	fields := map[string]string{"Front": "hi", "Back": "", "Reading": "日本[にほん]"}
	for _, tc := range []struct {
		tmpl, want string
	}{
		{"{{#Front}}F{{/Front}}{{^Back}}noback{{/Back}}", "Fnoback"},
		{"{{text:Front}} {{kana:Reading}} {{kanji:Reading}}", "hi にほん 日本"},
		{"{{=<% %>=}}<%Front%> {{Front}}", "hi {{Front}}"},
		{"<!-- {{Missing}} -->{{ Front }}", "<!-- {{Missing}} -->hi"},
		{"{{type:Back}}", "[[type:Back]]"},
		{"{{tts en_US:Front}}", "[anki:tts lang=en_US]hi[/anki:tts]"},
	} {
		q, _, err := Render(RenderInput{QFmt: tc.tmpl, AFmt: "", Fields: fields})
		if err != nil || q != tc.want {
			t.Errorf("%q: got %q, %v; want %q", tc.tmpl, q, err, tc.want)
		}
	}
	for _, bad := range []string{"{{Nope}}", "{{#Front}}x", "{{/Front}}", "{{#Front}}{{/Back}}"} {
		if _, _, err := Render(RenderInput{QFmt: bad, Fields: fields}); err == nil {
			t.Errorf("%q rendered without an error", bad)
		}
	}
}

func TestMediaRefs(t *testing.T) {
	got := MediaRefs(`<img src="a.png"> <img class=x src='b c.jpg'> <img src=d.gif> [sound:e.mp3] <img src="https://x/y.png">`)
	if !slices.Equal(got, []string{"a.png", "b c.jpg", "d.gif", "e.mp3"}) {
		t.Errorf("MediaRefs = %q", got)
	}
}

// TestRealPackage reads the package ANKI_PACKAGE names, when set, renders
// every card and checks that the media they refer to is there.
func TestRealPackage(t *testing.T) {
	path := os.Getenv("ANKI_PACKAGE")
	if path == "" {
		t.Skip("set ANKI_PACKAGE to a .apkg to read")
	}
	start := time.Now()
	p, err := OpenFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	t.Logf("version %d, schema %d, %d decks, %d note types, %d notes, %d cards, %d media files, opened in %v",
		p.Version, p.SchemaVersion, len(p.Decks), len(p.Notetypes), len(p.Notes), len(p.Cards), len(p.Media), time.Since(start))
	notes := map[int64]Note{}
	for _, n := range p.Notes {
		notes[n.ID] = n
	}
	failed, missing, studied := 0, map[string]bool{}, 0
	for i, c := range p.Cards {
		if c.Type != CardNew {
			studied++
		}
		q, a, _, err := p.RenderCard(notes[c.NoteID], c)
		if err != nil {
			if failed < 5 {
				t.Errorf("card %d: %v", c.ID, err)
			}
			failed++
			continue
		}
		for _, ref := range MediaRefs(q + a) {
			if _, ok := p.MediaFile(ref); !ok {
				missing[ref] = true
			}
		}
		if i < 2 {
			t.Logf("card %d\n  Q: %.200s\n  A: %.300s", c.ID, TextLine(q), TextLine(a))
		}
	}
	t.Logf("%d cards studied, %d failed to render, %d media references missing", studied, failed, len(missing))
	if len(p.Media) > 0 {
		data, err := p.ReadMedia(p.Media[0])
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("media %s: %d bytes", p.Media[0].Name, len(data))
	}
}
