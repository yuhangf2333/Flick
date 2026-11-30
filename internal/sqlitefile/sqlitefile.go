// Package sqlitefile reads SQLite database files in pure Go, without cgo
// or SQLite itself, so that it builds for desktops, phones and browsers
// (js/wasm) alike.
//
// It is read-only and follows the file format described at
// https://www.sqlite.org/fileformat2.html: rowid tables, WITHOUT ROWID
// tables, overflow pages and the three text encodings. It scans whole
// tables; it does not run SQL. That is all an importer of Anki's
// collections needs.
package sqlitefile

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"strings"
	"unicode/utf16"
)

// ErrCorrupt reports a file that is not a well-formed SQLite database.
var ErrCorrupt = errors.New("sqlitefile: database is malformed")

const headerMagic = "SQLite format 3\x00"

// Page types of b-tree pages.
const (
	pageIndexInterior = 0x02
	pageTableInterior = 0x05
	pageIndexLeaf     = 0x0a
	pageTableLeaf     = 0x0d
)

// DB is an open database file.
type DB struct {
	r        io.ReaderAt
	pageSize int
	usable   int // page size less the reserved bytes at the end of each page
	pages    uint32
	encoding int // 1 UTF-8, 2 UTF-16le, 3 UTF-16be

	schema []SchemaEntry
}

// SchemaEntry is a row of the sqlite_schema table.
type SchemaEntry struct {
	Type     string // "table", "index", "view" or "trigger"
	Name     string
	TblName  string
	RootPage uint32
	SQL      string
}

// Open reads the header and the schema of the database in r, size bytes
// long. r must stay readable while the DB is used.
func Open(r io.ReaderAt, size int64) (*DB, error) {
	var hdr [100]byte
	if _, err := r.ReadAt(hdr[:], 0); err != nil {
		return nil, fmt.Errorf("sqlitefile: reading header: %w", err)
	}
	if string(hdr[:16]) != headerMagic {
		return nil, errors.New("sqlitefile: not an SQLite database")
	}
	db := &DB{r: r}
	db.pageSize = int(binary.BigEndian.Uint16(hdr[16:]))
	if db.pageSize == 1 {
		db.pageSize = 65536
	}
	if db.pageSize < 512 || db.pageSize&(db.pageSize-1) != 0 {
		return nil, ErrCorrupt
	}
	if hdr[19] > 2 { // read version: 1 legacy, 2 WAL
		return nil, fmt.Errorf("sqlitefile: unsupported read version %d", hdr[19])
	}
	db.usable = db.pageSize - int(hdr[20])
	if db.usable < 480 {
		return nil, ErrCorrupt
	}
	// The size in the header is valid only while the "version-valid-for"
	// number matches the change counter.
	db.pages = binary.BigEndian.Uint32(hdr[28:])
	if db.pages == 0 || binary.BigEndian.Uint32(hdr[92:]) != binary.BigEndian.Uint32(hdr[24:]) {
		db.pages = uint32(size / int64(db.pageSize))
	}
	if max := uint32(size / int64(db.pageSize)); db.pages > max {
		db.pages = max
	}
	db.encoding = int(binary.BigEndian.Uint32(hdr[56:]))
	if db.encoding == 0 {
		db.encoding = 1
	}
	if db.encoding < 1 || db.encoding > 3 {
		return nil, ErrCorrupt
	}
	if err := db.readSchema(); err != nil {
		return nil, err
	}
	return db, nil
}

// Schema returns the rows of sqlite_schema.
func (db *DB) Schema() []SchemaEntry { return db.schema }

func (db *DB) readSchema() error {
	return db.walkTable(1, func(_ int64, payload []byte) error {
		vals, err := db.decodeRecord(payload)
		if err != nil {
			return err
		}
		if len(vals) < 5 {
			return ErrCorrupt
		}
		e := SchemaEntry{}
		e.Type, _ = vals[0].(string)
		e.Name, _ = vals[1].(string)
		e.TblName, _ = vals[2].(string)
		if n, ok := vals[3].(int64); ok {
			e.RootPage = uint32(n)
		}
		e.SQL, _ = vals[4].(string)
		db.schema = append(db.schema, e)
		return nil
	})
}

// HasTable reports whether the database has a table of that name.
func (db *DB) HasTable(name string) bool {
	for _, e := range db.schema {
		if e.Type == "table" && strings.EqualFold(e.Name, name) {
			return true
		}
	}
	return false
}

func (db *DB) page(n uint32) ([]byte, error) {
	if n == 0 || n > db.pages {
		return nil, fmt.Errorf("%w: page %d out of range", ErrCorrupt, n)
	}
	buf := make([]byte, db.pageSize)
	if _, err := db.r.ReadAt(buf, int64(n-1)*int64(db.pageSize)); err != nil && !(errors.Is(err, io.EOF) && n == db.pages) {
		return nil, fmt.Errorf("sqlitefile: reading page %d: %w", n, err)
	}
	return buf, nil
}

type btreePage struct {
	typ       byte
	data      []byte
	cells     []int  // offsets of the cells, in key order
	rightMost uint32 // interior pages only
}

func (db *DB) btree(n uint32) (*btreePage, error) {
	data, err := db.page(n)
	if err != nil {
		return nil, err
	}
	off := 0
	if n == 1 {
		off = 100
	}
	if off+8 > len(data) {
		return nil, ErrCorrupt
	}
	p := &btreePage{typ: data[off], data: data}
	ncells := int(binary.BigEndian.Uint16(data[off+3:]))
	hdrLen := 8
	switch p.typ {
	case pageTableInterior, pageIndexInterior:
		hdrLen = 12
		p.rightMost = binary.BigEndian.Uint32(data[off+8:])
	case pageTableLeaf, pageIndexLeaf:
	default:
		return nil, fmt.Errorf("%w: page %d has type %#x", ErrCorrupt, n, p.typ)
	}
	ptrs := off + hdrLen
	if ptrs+2*ncells > db.usable {
		return nil, ErrCorrupt
	}
	p.cells = make([]int, ncells)
	for i := range p.cells {
		c := int(binary.BigEndian.Uint16(data[ptrs+2*i:]))
		if c < ptrs || c >= db.usable {
			return nil, ErrCorrupt
		}
		p.cells[i] = c
	}
	return p, nil
}

// walkTable calls fn with the rowid and record of every row of the table
// b-tree rooted at root, in rowid order.
func (db *DB) walkTable(root uint32, fn func(rowid int64, payload []byte) error) error {
	return db.walk(root, 0, true, func(rowid int64, payload []byte) error { return fn(rowid, payload) })
}

// walkIndex calls fn with every record of the index b-tree rooted at root,
// in key order.
func (db *DB) walkIndex(root uint32, fn func(payload []byte) error) error {
	return db.walk(root, 0, false, func(_ int64, payload []byte) error { return fn(payload) })
}

func (db *DB) walk(n uint32, depth int, table bool, fn func(int64, []byte) error) error {
	if depth > 40 { // far deeper than any real tree: a cycle
		return fmt.Errorf("%w: b-tree too deep", ErrCorrupt)
	}
	p, err := db.btree(n)
	if err != nil {
		return err
	}
	switch p.typ {
	case pageTableLeaf:
		if !table {
			return ErrCorrupt
		}
		for _, c := range p.cells {
			size, k := varint(p.data[c:db.usable])
			rowid, k2 := varint(p.data[c+k : db.usable])
			if k == 0 || k2 == 0 {
				return ErrCorrupt
			}
			payload, err := db.payload(p.data, c+k+k2, int64(size), true)
			if err != nil {
				return err
			}
			if err := fn(int64(rowid), payload); err != nil {
				return err
			}
		}
	case pageTableInterior:
		if !table {
			return ErrCorrupt
		}
		for _, c := range p.cells {
			if c+4 > db.usable {
				return ErrCorrupt
			}
			if err := db.walk(binary.BigEndian.Uint32(p.data[c:]), depth+1, table, fn); err != nil {
				return err
			}
		}
		return db.walk(p.rightMost, depth+1, table, fn)
	case pageIndexLeaf:
		if table {
			return ErrCorrupt
		}
		for _, c := range p.cells {
			size, k := varint(p.data[c:db.usable])
			if k == 0 {
				return ErrCorrupt
			}
			payload, err := db.payload(p.data, c+k, int64(size), false)
			if err != nil {
				return err
			}
			if err := fn(0, payload); err != nil {
				return err
			}
		}
	case pageIndexInterior:
		if table {
			return ErrCorrupt
		}
		// Unlike a table's, an index's interior cells hold entries too,
		// which sort between the child to their left and the next.
		for _, c := range p.cells {
			if c+4 > db.usable {
				return ErrCorrupt
			}
			if err := db.walk(binary.BigEndian.Uint32(p.data[c:]), depth+1, table, fn); err != nil {
				return err
			}
			size, k := varint(p.data[c+4 : db.usable])
			if k == 0 {
				return ErrCorrupt
			}
			payload, err := db.payload(p.data, c+4+k, int64(size), false)
			if err != nil {
				return err
			}
			if err := fn(0, payload); err != nil {
				return err
			}
		}
		return db.walk(p.rightMost, depth+1, table, fn)
	}
	return nil
}

// payload returns the size bytes of a cell's payload starting at off in
// page, following its overflow pages.
func (db *DB) payload(page []byte, off int, size int64, table bool) ([]byte, error) {
	u := db.usable
	maxLocal := u - 35
	if !table {
		maxLocal = (u-12)*64/255 - 23
	}
	if size < 0 || size > math.MaxInt32 {
		return nil, ErrCorrupt
	}
	p := int(size)
	if p <= maxLocal {
		if off+p > u {
			return nil, ErrCorrupt
		}
		return page[off : off+p], nil
	}
	minLocal := (u-12)*32/255 - 23
	local := minLocal + (p-minLocal)%(u-4)
	if local > maxLocal {
		local = minLocal
	}
	if off+local+4 > u {
		return nil, ErrCorrupt
	}
	out := make([]byte, 0, p)
	out = append(out, page[off:off+local]...)
	next := binary.BigEndian.Uint32(page[off+local:])
	for hops := uint32(0); len(out) < p; hops++ {
		if next == 0 || hops > db.pages {
			return nil, fmt.Errorf("%w: overflow chain ends early", ErrCorrupt)
		}
		ov, err := db.page(next)
		if err != nil {
			return nil, err
		}
		next = binary.BigEndian.Uint32(ov)
		n := min(u-4, p-len(out))
		out = append(out, ov[4:4+n]...)
	}
	return out, nil
}

// varint decodes SQLite's big-endian variable-length integer, returning it
// and its length, or a length of 0 if b ends first.
func varint(b []byte) (uint64, int) {
	var v uint64
	for i := 0; i < 9; i++ {
		if i >= len(b) {
			return 0, 0
		}
		if i == 8 {
			return v<<8 | uint64(b[i]), 9
		}
		v = v<<7 | uint64(b[i]&0x7f)
		if b[i]&0x80 == 0 {
			return v, i + 1
		}
	}
	return v, 9
}

// decodeRecord decodes a record into nil, int64, float64, string and
// []byte values. Strings and byte slices are copies.
func (db *DB) decodeRecord(b []byte) ([]any, error) {
	hdrLen, k := varint(b)
	if k == 0 || hdrLen > uint64(len(b)) || hdrLen < uint64(k) {
		return nil, ErrCorrupt
	}
	types := b[k:hdrLen]
	body := b[hdrLen:]
	var vals []any
	for len(types) > 0 {
		t, n := varint(types)
		if n == 0 {
			return nil, ErrCorrupt
		}
		types = types[n:]
		size := serialSize(t)
		if size < 0 || size > len(body) {
			return nil, ErrCorrupt
		}
		v := body[:size]
		body = body[size:]
		switch {
		case t == 0:
			vals = append(vals, nil)
		case t >= 1 && t <= 6:
			vals = append(vals, beInt(v))
		case t == 7:
			vals = append(vals, math.Float64frombits(binary.BigEndian.Uint64(v)))
		case t == 8:
			vals = append(vals, int64(0))
		case t == 9:
			vals = append(vals, int64(1))
		case t >= 12 && t%2 == 0:
			vals = append(vals, append([]byte(nil), v...))
		case t >= 13:
			vals = append(vals, db.text(v))
		default:
			return nil, ErrCorrupt
		}
	}
	return vals, nil
}

func serialSize(t uint64) int {
	switch {
	case t <= 4:
		return int(t)
	case t == 5:
		return 6
	case t == 6 || t == 7:
		return 8
	case t == 8 || t == 9:
		return 0
	case t == 10 || t == 11:
		return -1
	case t > math.MaxInt32:
		return -1
	case t%2 == 0:
		return int(t-12) / 2
	default:
		return int(t-13) / 2
	}
}

// beInt sign-extends a big-endian two's complement integer of 1 to 8 bytes.
func beInt(b []byte) int64 {
	var v int64
	if len(b) > 0 && b[0]&0x80 != 0 {
		v = -1
	}
	for _, c := range b {
		v = v<<8 | int64(c)
	}
	return v
}

func (db *DB) text(b []byte) string {
	if db.encoding == 1 {
		return string(b)
	}
	u := make([]uint16, len(b)/2)
	for i := range u {
		if db.encoding == 2 {
			u[i] = binary.LittleEndian.Uint16(b[2*i:])
		} else {
			u[i] = binary.BigEndian.Uint16(b[2*i:])
		}
	}
	return string(utf16.Decode(u))
}
