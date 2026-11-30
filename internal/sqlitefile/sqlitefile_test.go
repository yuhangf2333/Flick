package sqlitefile

import (
	"bytes"
	"fmt"
	"os"
	"strings"
	"testing"
)

// testdata/sample.db comes from tools/gen_fixtures.py --sqlite.
func openSample(t *testing.T) *DB {
	t.Helper()
	data, err := os.ReadFile("testdata/sample.db")
	if err != nil {
		t.Fatal(err)
	}
	db, err := Open(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	return db
}

func TestRowidTable(t *testing.T) {
	db := openSample(t)
	if db.pageSize != 1024 {
		t.Fatalf("page size %d", db.pageSize)
	}
	tbl, err := db.Table("ITEMS")
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(tbl.Columns, ","); got != "id,name,n,f,b" {
		t.Fatalf("columns %s", got)
	}
	count := 0
	prev := int64(-1 << 62)
	err = tbl.Scan(func(r Row) error {
		count++
		id := r.Int("id")
		if id != r.Rowid {
			return fmt.Errorf("id %d, rowid %d", id, r.Rowid)
		}
		if id <= prev {
			return fmt.Errorf("rows out of order: %d after %d", id, prev)
		}
		prev = id
		switch {
		case id == 5000:
			want := bytes.Repeat(func() []byte {
				b := make([]byte, 256)
				for i := range b {
					b[i] = byte(i)
				}
				return b
			}(), 40)
			if !bytes.Equal(r.Bytes("b"), want) {
				return fmt.Errorf("overflowing blob differs (%d bytes)", len(r.Bytes("b")))
			}
			if r.Value("n") != nil || r.Value("f") != nil {
				return fmt.Errorf("NULLs read as %v, %v", r.Value("n"), r.Value("f"))
			}
		case id == -7:
			if r.Int("n") != 9223372036854775807 || r.Float("f") != -0.5 || r.String("name") != "negative id" {
				return fmt.Errorf("row -7: %v", r.Values)
			}
		default:
			i := id
			wantName := fmt.Sprintf("row-%d-", i) + strings.Repeat("字", int(i%40))
			if r.String("name") != wantName {
				return fmt.Errorf("row %d name %q", i, r.String("name"))
			}
			if r.Int("n") != i*3-4000 {
				return fmt.Errorf("row %d n %d", i, r.Int("n"))
			}
			if r.Float("f") != float64(i)/7 {
				return fmt.Errorf("row %d f %v", i, r.Float("f"))
			}
			if !bytes.Equal(r.Bytes("b"), bytes.Repeat([]byte{byte(i % 256)}, int(i%50))) {
				return fmt.Errorf("row %d blob %v", i, r.Bytes("b"))
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if count != 3002 {
		t.Fatalf("%d rows", count)
	}
}

func TestWithoutRowid(t *testing.T) {
	db := openSample(t)
	tbl, err := db.Table("pairs")
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	err = tbl.Scan(func(r Row) error {
		a := r.Int("a")
		if r.Int("b") != 1000-a {
			return fmt.Errorf("a %d b %d", a, r.Int("b"))
		}
		want := fmt.Sprintf("p%d-", a) + strings.Repeat("x", int(a%300))
		if r.String("label") != want {
			return fmt.Errorf("a %d label %q", a, r.String("label"))
		}
		count++
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if count != 1500 {
		t.Fatalf("%d rows", count)
	}
}

func TestAddedColumn(t *testing.T) {
	db := openSample(t)
	tbl, err := db.Table("late")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	tbl.Scan(func(r Row) error {
		got = append(got, fmt.Sprintf("%s=%d", r.String("k"), r.Int("extra")))
		return nil
	})
	if strings.Join(got, " ") != "old=42 new=7" {
		t.Fatalf("got %v", got)
	}
}

func TestParseCreateTable(t *testing.T) {
	for _, tc := range []struct {
		sql     string
		cols    string
		pk      string
		without bool
	}{
		{"CREATE TABLE col (\n  id integer PRIMARY KEY,\n  crt integer NOT NULL)", "id,crt", "id", false},
		{"CREATE TABLE fields (\n  ntid integer NOT NULL,\n  ord integer NOT NULL,\n  name text NOT NULL COLLATE unicase,\n  config blob NOT NULL,\n  PRIMARY KEY (ntid, ord)\n) without rowid", "ntid,ord,name,config", "ntid,ord", true},
		{`CREATE TABLE "a b" ([x y] VARCHAR(10) DEFAULT 'q,r', "z""w" int, CHECK (x > 0)) WITHOUT ROWID, STRICT`, "x y,z\"w", "", true},
	} {
		def, err := parseCreateTable(tc.sql)
		if err != nil {
			t.Fatal(err)
		}
		var cols []string
		for _, c := range def.columns {
			cols = append(cols, c.name)
		}
		if strings.Join(cols, ",") != tc.cols || strings.Join(def.primaryKey, ",") != tc.pk || def.withoutRowid != tc.without {
			t.Errorf("%s: cols %v pk %v without %v", tc.sql, cols, def.primaryKey, def.withoutRowid)
		}
	}
}

func TestVarint(t *testing.T) {
	for _, tc := range []struct {
		b []byte
		v uint64
		n int
	}{
		{[]byte{0x00}, 0, 1},
		{[]byte{0x7f}, 127, 1},
		{[]byte{0x81, 0x00}, 128, 2},
		{[]byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff}, ^uint64(0), 9},
		{[]byte{0x81}, 0, 0},
	} {
		v, n := varint(tc.b)
		if v != tc.v || n != tc.n {
			t.Errorf("varint(%x) = %d, %d", tc.b, v, n)
		}
	}
}

func TestNotSQLite(t *testing.T) {
	data := bytes.Repeat([]byte("x"), 200)
	if _, err := Open(bytes.NewReader(data), int64(len(data))); err == nil {
		t.Fatal("opened garbage")
	}
}
