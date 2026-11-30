package library

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/text/unicode/norm"

	"flick/internal/anki"
)

// Media no card uses
//------------------------------------------------------------------

// An Anki package carries every file of its collection's media folder,
// whether a note still uses it or not, and a deck's files stay when the
// deck is deleted. PruneMedia removes the files no note or note type of
// the library refers to, so that the media folder holds what the cards
// show and no more.

// prunableMedia is a store that can list and remove its files.
type prunableMedia interface {
	names() ([]string, error)
	remove(name string) (int64, error)
}

func (d *dirMedia) names() ([]string, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	entries, err := os.ReadDir(d.dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	var out []string
	for _, e := range entries {
		if e.Type().IsRegular() {
			out = append(out, e.Name())
		}
	}
	return out, err
}

func (d *dirMedia) remove(name string) (int64, error) {
	p, err := d.path(name)
	if err != nil {
		return 0, err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	st, err := os.Stat(p)
	if err != nil {
		return 0, err
	}
	return st.Size(), os.Remove(p)
}

func (m *memoryMedia) names() ([]string, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]string, 0, len(m.files))
	for name := range m.files {
		out = append(out, name)
	}
	return out, nil
}

func (m *memoryMedia) remove(name string) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := int64(len(m.files[name]))
	delete(m.files, name)
	return n, nil
}

// mediaKey is how names are compared: in NFC, as the package's media list
// is, and with any URL escapes undone.
func mediaKey(name string) string {
	if u, err := url.PathUnescape(name); err == nil {
		name = u
	}
	return norm.NFC.String(name)
}

// PruneMedia removes the media files that no note's fields, and no note
// type's templates or styling, refer to, and returns how many files and
// bytes it removed. Files whose names begin with "_", which Anki keeps
// for templates (fonts, scripts), stay.
func (l *Library) PruneMedia() (files int, bytes int64, err error) {
	store, ok := l.media.(prunableMedia)
	if !ok {
		return 0, 0, nil
	}
	// No import copies media meanwhile, and the notes stay as they are.
	l.importMu.Lock()
	defer l.importMu.Unlock()
	l.studyMu.RLock()
	defer l.studyMu.RUnlock()

	used := map[string]bool{}
	use := func(s string) {
		for _, name := range anki.MediaRefs(s) {
			used[mediaKey(name)] = true
		}
	}
	for _, n := range l.Notes {
		for _, f := range n.Fields {
			use(f)
		}
	}
	for _, nt := range l.Notetypes {
		use(nt.CSS)
		for _, t := range nt.Templates {
			use(t.QFmt)
			use(t.AFmt)
		}
	}
	names, err := store.names()
	if err != nil {
		return 0, 0, err
	}
	for _, name := range names {
		if strings.HasPrefix(name, "_") || strings.HasPrefix(name, ".") || used[mediaKey(name)] ||
			filepath.Ext(name) == ".tmp" {
			continue
		}
		n, err := store.remove(name)
		if err != nil {
			continue
		}
		files++
		bytes += n
	}
	return files, bytes, nil
}
