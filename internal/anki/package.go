// Package anki reads Anki's deck packages (.apkg) and collection packages
// (.colpkg), and renders their cards as Anki does.
//
// It follows Anki's own importer (rslib/src/import_export/package in
// github.com/ankitects/anki): a package is a zip holding a "meta" entry,
// an SQLite collection, a "media" list and the media files named by their
// index. Packages of Anki 2.1.50 and later keep the collection as
// collection.anki21b and the media zstd-compressed, the list in protobuf;
// older ones keep collection.anki21 or collection.anki2 and a JSON list.
package anki

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/klauspost/compress/zstd"
	"golang.org/x/text/unicode/norm"

	"douyin_word/internal/sqlitefile"
)

// Package versions, as Anki's PackageMetadata.Version.
const (
	VersionLegacy1 = 1 // collection.anki2
	VersionLegacy2 = 2 // collection.anki21
	VersionLatest  = 3 // collection.anki21b, zstd, protobuf media list
)

// ErrTooNew reports a package of a version this importer does not know.
var ErrTooNew = errors.New("anki: package made by a newer Anki; update the app")

// Package is an opened package: its collection and its media.
type Package struct {
	Version int
	*Collection
	Media []MediaFile

	files  map[string]*zip.File
	closer io.Closer
}

// MediaFile is a file of the package's media, as cards refer to it.
type MediaFile struct {
	Name    string // the name cards use, normalized to NFC
	Size    int64  // 0 if the package does not say
	zipName string
}

// OpenFile opens the package at path; Close closes the file.
func OpenFile(path string) (*Package, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	st, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, err
	}
	p, err := Open(f, st.Size())
	if err != nil {
		f.Close()
		return nil, err
	}
	p.closer = f
	return p, nil
}

// Close closes the file OpenFile opened.
func (p *Package) Close() error {
	if p.closer != nil {
		return p.closer.Close()
	}
	return nil
}

// Open reads the package in r, size bytes long, which must stay readable
// while its media is read.
func Open(r io.ReaderAt, size int64) (*Package, error) {
	zr, err := zip.NewReader(r, size)
	if err != nil {
		return nil, fmt.Errorf("anki: not an Anki package: %w", err)
	}
	p := &Package{files: make(map[string]*zip.File, len(zr.File))}
	for _, f := range zr.File {
		if p.files[f.Name] == nil {
			p.files[f.Name] = f // Keep the first entry of each name.
		}
	}
	if p.Version, err = p.readVersion(); err != nil {
		return nil, err
	}

	name := map[int]string{
		VersionLegacy1: "collection.anki2",
		VersionLegacy2: "collection.anki21",
		VersionLatest:  "collection.anki21b",
	}[p.Version]
	data, err := p.readEntry(name)
	if err != nil {
		return nil, fmt.Errorf("anki: reading %s: %w", name, err)
	}
	db, err := sqlitefile.Open(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("anki: %s: %w", name, err)
	}
	if p.Collection, err = readCollection(db); err != nil {
		return nil, err
	}
	if p.Media, err = p.readMediaList(); err != nil {
		return nil, err
	}
	return p, nil
}

func (p *Package) readVersion() (int, error) {
	if f := p.files["meta"]; f != nil {
		b, err := readAll(f)
		if err != nil {
			return 0, err
		}
		version := 0
		// PackageMetadata: version = 1.
		err = protoFields(b, func(f protoField) error {
			if f.num == 1 && f.wire == 0 {
				version = int(f.value)
			}
			return nil
		})
		if err != nil {
			return 0, err
		}
		if version < VersionLegacy1 || version > VersionLatest {
			return 0, ErrTooNew
		}
		return version, nil
	}
	if p.files["collection.anki21"] != nil {
		return VersionLegacy2, nil
	}
	if p.files["collection.anki2"] != nil {
		return VersionLegacy1, nil
	}
	return 0, errors.New("anki: not an Anki package: no collection inside")
}

func readAll(f *zip.File) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(rc)
}

// readEntry reads a zip entry, decompressing it if the package's version
// compresses its entries.
func (p *Package) readEntry(name string) ([]byte, error) {
	f := p.files[name]
	if f == nil {
		return nil, fmt.Errorf("%s missing from package", name)
	}
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	if p.Version != VersionLatest {
		return io.ReadAll(rc)
	}
	dec, err := zstd.NewReader(rc, zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxMemory(1<<32))
	if err != nil {
		return nil, err
	}
	defer dec.Close()
	var buf bytes.Buffer
	if f.UncompressedSize64 > 0 {
		buf.Grow(int(min(f.UncompressedSize64*3, 1<<28))) // zstd shrinks collections about threefold
	}
	if _, err := io.Copy(&buf, dec); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func (p *Package) readMediaList() ([]MediaFile, error) {
	if p.files["media"] == nil {
		return nil, nil // older AnkiDroid versions wrote none
	}
	data, err := p.readEntry("media")
	if err != nil {
		return nil, fmt.Errorf("anki: reading the media list: %w", err)
	}
	var files []MediaFile
	if p.Version != VersionLatest {
		// {"0": "apple.png", ...}
		var m map[string]string
		if err := json.Unmarshal(data, &m); err != nil {
			return nil, fmt.Errorf("anki: reading the media list: %w", err)
		}
		for zipName, name := range m {
			files = append(files, MediaFile{Name: name, zipName: zipName})
		}
		sort.Slice(files, func(i, j int) bool {
			a, _ := strconv.Atoi(files[i].zipName)
			b, _ := strconv.Atoi(files[j].zipName)
			return a < b
		})
	} else {
		// MediaEntries: repeated MediaEntry entries = 1, each
		// {name = 1, size = 2, sha1 = 3, legacy_zip_filename = 255}; an
		// entry's file is named by its index unless the last says otherwise.
		index := 0
		err := protoFields(data, func(f protoField) error {
			if f.num != 1 || f.wire != 2 {
				return nil
			}
			mf := MediaFile{zipName: strconv.Itoa(index)}
			index++
			err := protoFields(f.bytes, func(g protoField) error {
				switch g.num {
				case 1:
					mf.Name = string(g.bytes)
				case 2:
					mf.Size = int64(g.value)
				case 255:
					mf.zipName = strconv.FormatUint(g.value, 10)
				}
				return nil
			})
			files = append(files, mf)
			return err
		})
		if err != nil {
			return nil, fmt.Errorf("anki: reading the media list: %w", err)
		}
	}
	out := files[:0]
	for _, f := range files {
		if !SafeMediaName(f.Name) {
			continue // as Anki, which refuses such packages; skip the file instead
		}
		f.Name = norm.NFC.String(f.Name)
		out = append(out, f)
	}
	return out, nil
}

// SafeMediaName reports whether a media file's name is a plain file name,
// with no directories, that may be written into a media folder.
func SafeMediaName(name string) bool {
	if name == "" || name == "." || name == ".." || len(name) > 255 {
		return false
	}
	if strings.ContainsAny(name, "/\\:\x00") {
		return false
	}
	return true
}

// MediaFile returns the media file cards call name.
func (p *Package) MediaFile(name string) (MediaFile, bool) {
	name = norm.NFC.String(name)
	for _, f := range p.Media {
		if f.Name == name {
			return f, true
		}
	}
	return MediaFile{}, false
}

// ReadMedia returns the contents of a media file.
func (p *Package) ReadMedia(f MediaFile) ([]byte, error) {
	data, err := p.readEntry(f.zipName)
	if err != nil {
		return nil, fmt.Errorf("anki: media %s: %w", f.Name, err)
	}
	return data, nil
}
