package main

import (
	"database/sql"
	"fmt"
	"os"

	_ "modernc.org/sqlite"
)

const schema = `
CREATE TABLE IF NOT EXISTS users (
	id         INTEGER PRIMARY KEY,
	email      TEXT NOT NULL UNIQUE,
	google_sub TEXT UNIQUE,
	seq        INTEGER NOT NULL DEFAULT 0, -- last sync sequence number handed out
	created_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS sessions (
	token_hash   BLOB PRIMARY KEY,
	user_id      INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	device       TEXT NOT NULL DEFAULT '',
	created_at   INTEGER NOT NULL,
	last_used_at INTEGER NOT NULL,
	expires_at   INTEGER NOT NULL
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS sessions_user ON sessions(user_id);
CREATE TABLE IF NOT EXISTS login_codes (
	email      TEXT PRIMARY KEY,
	code_hash  BLOB NOT NULL,
	sent_at    INTEGER NOT NULL,
	expires_at INTEGER NOT NULL,
	attempts   INTEGER NOT NULL DEFAULT 0
) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS records (
	user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	collection TEXT NOT NULL,
	key        TEXT NOT NULL,
	value      BLOB,               -- JSON; NULL for a deletion
	updated_at INTEGER NOT NULL,   -- client clock, unix ms; newest write wins
	seq        INTEGER NOT NULL,   -- per-user order of arrival
	PRIMARY KEY (user_id, collection, key)
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS records_seq ON records(user_id, seq);
CREATE TABLE IF NOT EXISTS mail_days (
	day  TEXT PRIMARY KEY,
	sent INTEGER NOT NULL
) WITHOUT ROWID;
`

func openDB(path string) (*sql.DB, error) {
	dsn := "file:" + path + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)" +
		"&_pragma=foreign_keys(1)&_pragma=synchronous(NORMAL)&_txlock=immediate"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	// One connection serialises writers; SQLite on one small VPS is far from
	// being the bottleneck at this scale.
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("schema: %w", err)
	}
	if path != ":memory:" {
		os.Chmod(path, 0o600)
	}
	return db, nil
}

// backup writes a consistent copy of the live database to dst.
func backup(src, dst string) error {
	db, err := sql.Open("sqlite", "file:"+src+"?_pragma=busy_timeout(10000)")
	if err != nil {
		return err
	}
	defer db.Close()
	if _, err := os.Stat(dst); err == nil {
		return fmt.Errorf("%s already exists", dst)
	}
	if _, err = db.Exec("VACUUM INTO ?", dst); err != nil {
		return err
	}
	return os.Chmod(dst, 0o600)
}
