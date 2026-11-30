package main

import (
	"compress/gzip"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"time"
	"unicode/utf8"
)

const (
	maxChanges    = 1000
	maxValueBytes = 64 << 10
	maxSyncBody   = 8 << 20
	pageSize      = 1000
	maxClockAhead = 10 * time.Minute
)

var collectionRE = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)

// change is one record version. The server does not look inside value; the
// app decides what collections and keys mean (for example card progress keyed
// by note GUID and template, settings keyed by name, reviews keyed by a random id).
type change struct {
	Collection string          `json:"collection"`
	Key        string          `json:"key"`
	Value      json.RawMessage `json:"value,omitempty"`
	UpdatedAt  int64           `json:"updated_at"` // unix ms on the writing device
	Deleted    bool            `json:"deleted,omitempty"`
	Seq        int64           `json:"seq,omitempty"` // set by the server in responses
}

type syncRequest struct {
	Cursor  int64    `json:"cursor"`
	Changes []change `json:"changes"`
}

type syncResponse struct {
	Cursor  int64    `json:"cursor"`
	More    bool     `json:"more"`
	Changes []change `json:"changes"`
}

// sync pushes the device's changes and returns everything newer than its
// cursor that the device has not seen, in one round trip. Each key keeps the
// version with the latest updated_at. A pushed change that loses, or whose
// clock was too far ahead, comes back in the response so the device converges.
//
// If the cursor is ahead of the server (say after restoring a backup) the
// answer is 409 "reset": the device should push all its records with cursor 0.
func (s *server) sync(w http.ResponseWriter, r *http.Request, sess session) {
	body := io.Reader(http.MaxBytesReader(w, r.Body, maxSyncBody))
	if r.Header.Get("Content-Encoding") == "gzip" {
		zr, err := gzip.NewReader(body)
		if err != nil {
			writeError(w, http.StatusBadRequest, "bad_request")
			return
		}
		defer zr.Close()
		body = io.LimitReader(zr, maxSyncBody+1)
	}
	var req syncRequest
	dec := json.NewDecoder(body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request")
		return
	}
	if len(req.Changes) > maxChanges || req.Cursor < 0 {
		writeError(w, http.StatusBadRequest, "too_many_changes")
		return
	}
	for i := range req.Changes {
		c := &req.Changes[i]
		if !collectionRE.MatchString(c.Collection) || c.Key == "" || len(c.Key) > 256 ||
			!utf8.ValidString(c.Key) || len(c.Value) > maxValueBytes || c.UpdatedAt <= 0 {
			writeError(w, http.StatusBadRequest, "invalid_change")
			return
		}
		if c.Deleted {
			c.Value = nil
		} else if len(c.Value) == 0 || !json.Valid(c.Value) {
			writeError(w, http.StatusBadRequest, "invalid_change")
			return
		}
	}
	now := s.now()
	if !s.limits.allow("sync-user:"+strconv.FormatInt(sess.userID, 10), 120, time.Hour, now) {
		writeError(w, http.StatusTooManyRequests, "rate_limited")
		return
	}

	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		s.internal(w, err)
		return
	}
	defer tx.Rollback()
	var seq int64
	if err := tx.QueryRow("SELECT seq FROM users WHERE id = ?", sess.userID).Scan(&seq); err != nil {
		s.internal(w, err)
		return
	}
	if req.Cursor > seq {
		writeError(w, http.StatusConflict, "reset")
		return
	}

	type rowKey struct{ collection, key string }
	own := map[int64]bool{}   // seqs written by this request
	echo := map[rowKey]bool{} // keys whose server version the device must take
	inserted := 0
	ceiling := now.Add(maxClockAhead).UnixMilli()
	for _, c := range req.Changes {
		k := rowKey{c.Collection, c.Key}
		if c.UpdatedAt > ceiling {
			c.UpdatedAt = ceiling
			echo[k] = true
		}
		var current int64
		err := tx.QueryRow("SELECT updated_at FROM records WHERE user_id = ? AND collection = ? AND key = ?",
			sess.userID, c.Collection, c.Key).Scan(&current)
		exists := err == nil
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			s.internal(w, err)
			return
		}
		if exists && current >= c.UpdatedAt {
			echo[k] = true
			continue
		}
		if !exists {
			inserted++
		}
		seq++
		_, err = tx.Exec(`INSERT INTO records (user_id, collection, key, value, updated_at, seq) VALUES (?, ?, ?, ?, ?, ?)
			ON CONFLICT (user_id, collection, key) DO UPDATE SET value = excluded.value,
				updated_at = excluded.updated_at, seq = excluded.seq`,
			sess.userID, c.Collection, c.Key, nullable(c.Value), c.UpdatedAt, seq)
		if err != nil {
			s.internal(w, err)
			return
		}
		if !echo[k] {
			own[seq] = true
		}
	}
	if inserted > 0 {
		var total int
		if err := tx.QueryRow("SELECT count(*) FROM records WHERE user_id = ?", sess.userID).Scan(&total); err != nil {
			s.internal(w, err)
			return
		}
		if total > s.cfg.MaxRecords {
			writeError(w, http.StatusRequestEntityTooLarge, "quota")
			return
		}
	}
	if _, err := tx.Exec("UPDATE users SET seq = ? WHERE id = ?", seq, sess.userID); err != nil {
		s.internal(w, err)
		return
	}

	resp := syncResponse{Cursor: seq, Changes: []change{}}
	sent := map[int64]bool{}
	rows, err := tx.Query(`SELECT collection, key, value, updated_at, seq FROM records
		WHERE user_id = ? AND seq > ? ORDER BY seq LIMIT ?`, sess.userID, req.Cursor, pageSize+1)
	if err != nil {
		s.internal(w, err)
		return
	}
	n := 0
	for rows.Next() {
		var c change
		var value []byte
		if err := rows.Scan(&c.Collection, &c.Key, &value, &c.UpdatedAt, &c.Seq); err != nil {
			rows.Close()
			s.internal(w, err)
			return
		}
		if n++; n > pageSize {
			resp.More = true
			break
		}
		resp.Cursor = c.Seq
		if own[c.Seq] {
			continue
		}
		setValue(&c, value)
		resp.Changes = append(resp.Changes, c)
		sent[c.Seq] = true
	}
	rows.Close()
	if !resp.More {
		resp.Cursor = seq
	}
	for k := range echo {
		var c change
		var value []byte
		err := tx.QueryRow("SELECT collection, key, value, updated_at, seq FROM records WHERE user_id = ? AND collection = ? AND key = ?",
			sess.userID, k.collection, k.key).Scan(&c.Collection, &c.Key, &value, &c.UpdatedAt, &c.Seq)
		if err != nil {
			s.internal(w, err)
			return
		}
		if !sent[c.Seq] {
			setValue(&c, value)
			resp.Changes = append(resp.Changes, c)
		}
	}
	if err := tx.Commit(); err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func setValue(c *change, value []byte) {
	if value == nil {
		c.Deleted = true
	} else {
		c.Value = value
	}
}

func nullable(b []byte) any {
	if b == nil {
		return nil
	}
	return []byte(b)
}
