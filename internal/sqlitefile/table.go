package sqlitefile

import (
	"fmt"
	"strconv"
	"strings"
)

// Table is a table of the database, with the columns its CREATE TABLE
// statement declares.
type Table struct {
	db      *DB
	Name    string
	Columns []string

	root         uint32
	withoutRowid bool
	rowidAlias   int   // the INTEGER PRIMARY KEY column, or -1
	order        []int // WITHOUT ROWID: column of each value of a record
	defaults     []any // values of columns that rows written before ALTER TABLE ADD COLUMN lack
	index        map[string]int
}

// Table returns the table of that name, which is matched without regard
// to case as SQL does.
func (db *DB) Table(name string) (*Table, error) {
	for _, e := range db.schema {
		if e.Type != "table" || !strings.EqualFold(e.Name, name) {
			continue
		}
		def, err := parseCreateTable(e.SQL)
		if err != nil {
			return nil, fmt.Errorf("sqlitefile: table %s: %w", e.Name, err)
		}
		t := &Table{
			db:           db,
			Name:         e.Name,
			root:         e.RootPage,
			withoutRowid: def.withoutRowid,
			rowidAlias:   -1,
			index:        map[string]int{},
		}
		for i, c := range def.columns {
			t.Columns = append(t.Columns, c.name)
			t.defaults = append(t.defaults, c.def)
			t.index[strings.ToLower(c.name)] = i
		}
		pk := def.primaryKey
		if !def.withoutRowid {
			// A column declared INTEGER PRIMARY KEY stands for the rowid,
			// and its records hold NULL in its place.
			if len(pk) == 1 {
				i := t.ColumnIndex(pk[0])
				if i >= 0 && strings.EqualFold(def.columns[i].typ, "INTEGER") && !def.pkDesc {
					t.rowidAlias = i
				}
			}
		} else {
			// Records of a WITHOUT ROWID table start with the primary
			// key's columns, then hold the others in their order.
			seen := map[int]bool{}
			for _, name := range pk {
				i := t.ColumnIndex(name)
				if i < 0 {
					return nil, fmt.Errorf("sqlitefile: table %s: primary key names unknown column %q", e.Name, name)
				}
				if !seen[i] {
					seen[i] = true
					t.order = append(t.order, i)
				}
			}
			for i := range def.columns {
				if !seen[i] {
					t.order = append(t.order, i)
				}
			}
		}
		return t, nil
	}
	return nil, fmt.Errorf("sqlitefile: no table %q", name)
}

// ColumnIndex returns the index of a column, matched without regard to
// case, or -1.
func (t *Table) ColumnIndex(name string) int {
	if i, ok := t.index[strings.ToLower(name)]; ok {
		return i
	}
	return -1
}

// Row is a row of a table, valid only during the Scan callback that
// receives it, though the values it returns stay valid.
type Row struct {
	t      *Table
	Rowid  int64 // 0 in WITHOUT ROWID tables
	Values []any // in the table's column order: nil, int64, float64, string or []byte
}

// Scan calls fn with every row of the table, in the order of its key,
// until fn returns an error, which Scan returns.
func (t *Table) Scan(fn func(Row) error) error {
	n := len(t.Columns)
	build := func(rowid int64, payload []byte) error {
		rec, err := t.db.decodeRecord(payload)
		if err != nil {
			return err
		}
		vals := make([]any, n)
		copy(vals, t.defaults)
		if t.withoutRowid {
			for i, v := range rec {
				if i < len(t.order) {
					vals[t.order[i]] = v
				}
			}
		} else {
			copy(vals, rec)
			if t.rowidAlias >= 0 {
				vals[t.rowidAlias] = rowid
			}
		}
		return fn(Row{t: t, Rowid: rowid, Values: vals})
	}
	if t.withoutRowid {
		return t.db.walkIndex(t.root, func(p []byte) error { return build(0, p) })
	}
	return t.db.walkTable(t.root, build)
}

// Value returns the value of the named column, or nil.
func (r Row) Value(column string) any {
	i := r.t.ColumnIndex(column)
	if i < 0 {
		return nil
	}
	return r.Values[i]
}

// Int returns the named column as an integer, converting text and reals as
// SQLite's integer affinity would.
func (r Row) Int(column string) int64 {
	switch v := r.Value(column).(type) {
	case int64:
		return v
	case float64:
		return int64(v)
	case string:
		n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
		if err != nil {
			f, _ := strconv.ParseFloat(strings.TrimSpace(v), 64)
			return int64(f)
		}
		return n
	case []byte:
		n, _ := strconv.ParseInt(string(v), 10, 64)
		return n
	}
	return 0
}

// Float returns the named column as a real number.
func (r Row) Float(column string) float64 {
	switch v := r.Value(column).(type) {
	case int64:
		return float64(v)
	case float64:
		return v
	case string:
		f, _ := strconv.ParseFloat(strings.TrimSpace(v), 64)
		return f
	}
	return 0
}

// String returns the named column as text; numbers are formatted.
func (r Row) String(column string) string {
	switch v := r.Value(column).(type) {
	case string:
		return v
	case []byte:
		return string(v)
	case int64:
		return strconv.FormatInt(v, 10)
	case float64:
		return strconv.FormatFloat(v, 'g', -1, 64)
	}
	return ""
}

// Bytes returns the named column as bytes.
func (r Row) Bytes(column string) []byte {
	switch v := r.Value(column).(type) {
	case []byte:
		return v
	case string:
		return []byte(v)
	}
	return nil
}

// CREATE TABLE parsing
//----------------------------------------

type columnDef struct {
	name string
	typ  string
	def  any
}

type tableDef struct {
	columns      []columnDef
	primaryKey   []string
	pkDesc       bool
	withoutRowid bool
}

type token struct {
	text   string
	quoted bool // an identifier or string in quotes: never a keyword
}

func (t token) is(kw string) bool { return !t.quoted && strings.EqualFold(t.text, kw) }

func tokenize(sql string) ([]token, error) {
	var toks []token
	for i := 0; i < len(sql); {
		c := sql[i]
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f':
			i++
		case c == '-' && i+1 < len(sql) && sql[i+1] == '-':
			for i < len(sql) && sql[i] != '\n' {
				i++
			}
		case c == '/' && i+1 < len(sql) && sql[i+1] == '*':
			end := strings.Index(sql[i+2:], "*/")
			if end < 0 {
				return nil, fmt.Errorf("unterminated comment")
			}
			i += end + 4
		case c == '"' || c == '`' || c == '\'' || c == '[':
			closing := c
			if c == '[' {
				closing = ']'
			}
			var b strings.Builder
			j := i + 1
			for {
				if j >= len(sql) {
					return nil, fmt.Errorf("unterminated quote")
				}
				if sql[j] == closing {
					if closing != ']' && j+1 < len(sql) && sql[j+1] == closing { // doubled quote
						b.WriteByte(closing)
						j += 2
						continue
					}
					break
				}
				b.WriteByte(sql[j])
				j++
			}
			text := b.String()
			if c == '\'' {
				text = "'" + text // marks a string literal
			}
			toks = append(toks, token{text: text, quoted: true})
			i = j + 1
		case c == '(' || c == ')' || c == ',':
			toks = append(toks, token{text: string(c)})
			i++
		default:
			j := i
			for j < len(sql) && !strings.ContainsRune(" \t\n\r\f(),\"`'[", rune(sql[j])) {
				j++
			}
			if j == i {
				j++
			}
			toks = append(toks, token{text: sql[i:j]})
			i = j
		}
	}
	return toks, nil
}

var constraintStarts = []string{"CONSTRAINT", "PRIMARY", "UNIQUE", "CHECK", "FOREIGN"}

var columnConstraintWords = []string{
	"CONSTRAINT", "PRIMARY", "NOT", "NULL", "UNIQUE", "CHECK", "DEFAULT",
	"COLLATE", "REFERENCES", "GENERATED", "AS",
}

func isAny(t token, words []string) bool {
	for _, w := range words {
		if t.is(w) {
			return true
		}
	}
	return false
}

func parseCreateTable(sql string) (*tableDef, error) {
	toks, err := tokenize(sql)
	if err != nil {
		return nil, err
	}
	open := -1
	for i, t := range toks {
		if t.text == "(" && !t.quoted {
			open = i
			break
		}
	}
	if open < 0 {
		return nil, fmt.Errorf("no column list in %q", sql)
	}
	// Split the column list at its top-level commas.
	var defs [][]token
	var cur []token
	depth := 0
	closeAt := -1
	for i := open + 1; i < len(toks); i++ {
		t := toks[i]
		if !t.quoted {
			switch t.text {
			case "(":
				depth++
			case ")":
				if depth == 0 {
					closeAt = i
				}
				depth--
			case ",":
				if depth == 0 {
					defs = append(defs, cur)
					cur = nil
					continue
				}
			}
		}
		if closeAt >= 0 {
			break
		}
		cur = append(cur, t)
	}
	if closeAt < 0 {
		return nil, fmt.Errorf("unbalanced parentheses in %q", sql)
	}
	defs = append(defs, cur)

	td := &tableDef{}
	for _, opt := range splitOptions(toks[closeAt+1:]) {
		if len(opt) == 2 && opt[0].is("WITHOUT") && opt[1].is("ROWID") {
			td.withoutRowid = true
		}
	}
	for _, d := range defs {
		if len(d) == 0 {
			continue
		}
		if isAny(d[0], constraintStarts) {
			// A table constraint; only the primary key matters here.
			for i := 0; i+1 < len(d); i++ {
				if d[i].is("PRIMARY") && d[i+1].is("KEY") {
					td.primaryKey, td.pkDesc = parseKeyColumns(d[i+2:])
				}
			}
			continue
		}
		c := columnDef{name: d[0].text}
		i := 1
		var typ []string
		for ; i < len(d) && !isAny(d[i], columnConstraintWords); i++ {
			if d[i].text == "(" { // a size, as VARCHAR(20): not part of the name
				for i < len(d) && d[i].text != ")" {
					i++
				}
				continue
			}
			typ = append(typ, d[i].text)
		}
		c.typ = strings.Join(typ, " ")
		for ; i < len(d); i++ {
			switch {
			case d[i].is("PRIMARY") && i+1 < len(d) && d[i+1].is("KEY"):
				td.primaryKey = []string{c.name}
				td.pkDesc = i+2 < len(d) && d[i+2].is("DESC")
			case d[i].is("DEFAULT") && i+1 < len(d):
				c.def = literal(d[i+1:])
			}
		}
		td.columns = append(td.columns, c)
	}
	return td, nil
}

// splitOptions splits what follows the column list, as "WITHOUT ROWID,
// STRICT", into its options.
func splitOptions(toks []token) [][]token {
	var out [][]token
	var cur []token
	for _, t := range toks {
		if t.text == "," && !t.quoted {
			out = append(out, cur)
			cur = nil
			continue
		}
		cur = append(cur, t)
	}
	return append(out, cur)
}

// parseKeyColumns reads "(a, b DESC)" into its column names.
func parseKeyColumns(toks []token) ([]string, bool) {
	var names []string
	desc := false
	expectName := true
	for _, t := range toks {
		if !t.quoted && t.text == "(" {
			continue
		}
		if !t.quoted && t.text == ")" {
			break
		}
		if !t.quoted && t.text == "," {
			expectName = true
			continue
		}
		if expectName {
			names = append(names, t.text)
			expectName = false
		} else if t.is("DESC") {
			desc = true
		}
	}
	return names, desc
}

// literal evaluates a DEFAULT's value when it is a plain literal.
func literal(toks []token) any {
	if len(toks) == 0 {
		return nil
	}
	sign := ""
	if !toks[0].quoted && (toks[0].text == "-" || toks[0].text == "+") && len(toks) > 1 {
		sign, toks = toks[0].text, toks[1:]
	}
	t := toks[0]
	if t.quoted {
		if strings.HasPrefix(t.text, "'") {
			return t.text[1:]
		}
		return nil
	}
	if t.is("NULL") {
		return nil
	}
	s := t.text
	if strings.HasPrefix(s, "-") || strings.HasPrefix(s, "+") {
		sign, s = s[:1], s[1:]
	}
	if n, err := strconv.ParseInt(sign+s, 10, 64); err == nil {
		return n
	}
	if f, err := strconv.ParseFloat(sign+s, 64); err == nil {
		return f
	}
	if t.is("TRUE") {
		return int64(1)
	}
	if t.is("FALSE") {
		return int64(0)
	}
	return nil
}
