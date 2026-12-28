// Package store persists agent state in SQLite or in memory.
package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sync"

	_ "modernc.org/sqlite"
)

// Entry is a document to write or delete in a transaction.
type Entry struct {
	Collection string
	ID         string
	Value      any
	Delete     bool
}

// Store is a collection of JSON documents.
type Store interface {
	Put(entries ...Entry) error
	Load(collection string) (map[string]json.RawMessage, error)
	Close() error
}

// Memory is a non-persistent store.
type Memory struct {
	mu   sync.RWMutex
	data map[string]map[string]json.RawMessage
}

func NewMemory() *Memory {
	return &Memory{data: map[string]map[string]json.RawMessage{}}
}

func (m *Memory) Put(entries ...Entry) error {
	encoded := make([][]byte, len(entries))
	for i, e := range entries {
		if !e.Delete {
			b, err := json.Marshal(e.Value)
			if err != nil {
				return err
			}
			encoded[i] = b
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, e := range entries {
		if m.data[e.Collection] == nil {
			m.data[e.Collection] = map[string]json.RawMessage{}
		}
		if e.Delete {
			delete(m.data[e.Collection], e.ID)
		} else {
			m.data[e.Collection][e.ID] = encoded[i]
		}
	}
	return nil
}

func (m *Memory) Load(collection string) (map[string]json.RawMessage, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make(map[string]json.RawMessage, len(m.data[collection]))
	for k, v := range m.data[collection] {
		out[k] = append(json.RawMessage(nil), v...)
	}
	return out, nil
}

func (m *Memory) Close() error { return nil }

// SQLite stores documents in a local SQLite database.
type SQLite struct {
	db *sql.DB
}

func Open(path string) (*SQLite, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(abs, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := f.Close(); err != nil {
		return nil, err
	}
	q := url.Values{}
	for _, p := range []string{"busy_timeout(5000)", "journal_mode(WAL)", "synchronous(FULL)", "foreign_keys(ON)"} {
		q.Add("_pragma", p)
	}
	q.Set("_txlock", "immediate")
	u := url.URL{Scheme: "file", Path: filepath.ToSlash(abs), RawQuery: q.Encode()}
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return nil, err
	}
	// Services keep their working state in memory and serialize database writes.
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	fail := func(err error) (*SQLite, error) {
		db.Close()
		return nil, fmt.Errorf("open database %s: %w", path, err)
	}
	if err := db.Ping(); err != nil {
		return fail(err)
	}
	var version int
	if err := db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return fail(err)
	}
	if version > 1 {
		return fail(fmt.Errorf("unsupported database version %d", version))
	}
	if version == 0 {
		tx, err := db.Begin()
		if err != nil {
			return fail(err)
		}
		_, err = tx.Exec(`CREATE TABLE documents (
			collection TEXT NOT NULL,
			id TEXT NOT NULL,
			data BLOB NOT NULL,
			PRIMARY KEY (collection, id)
		);
		PRAGMA user_version = 1;`)
		if err != nil {
			tx.Rollback()
			return fail(err)
		}
		if err := tx.Commit(); err != nil {
			return fail(err)
		}
	}
	return &SQLite{db: db}, nil
}

func (s *SQLite) Put(entries ...Entry) error {
	if len(entries) == 0 {
		return nil
	}
	tx, err := s.db.BeginTx(context.Background(), nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, e := range entries {
		if e.Delete {
			_, err = tx.Exec("DELETE FROM documents WHERE collection = ? AND id = ?", e.Collection, e.ID)
		} else {
			var b []byte
			b, err = json.Marshal(e.Value)
			if err == nil {
				_, err = tx.Exec(`INSERT INTO documents(collection, id, data) VALUES (?, ?, ?)
					ON CONFLICT(collection, id) DO UPDATE SET data = excluded.data`, e.Collection, e.ID, b)
			}
		}
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *SQLite) Load(collection string) (map[string]json.RawMessage, error) {
	rows, err := s.db.Query("SELECT id, data FROM documents WHERE collection = ?", collection)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]json.RawMessage{}
	for rows.Next() {
		var id string
		var data []byte
		if err := rows.Scan(&id, &data); err != nil {
			return nil, err
		}
		out[id] = json.RawMessage(data)
	}
	return out, rows.Err()
}

func (s *SQLite) Close() error { return s.db.Close() }

// ReadAll decodes every document in a collection.
func ReadAll[T any](s Store, collection string) (map[string]T, error) {
	raw, err := s.Load(collection)
	if err != nil {
		return nil, err
	}
	out := make(map[string]T, len(raw))
	for id, data := range raw {
		var v T
		if err := json.Unmarshal(data, &v); err != nil {
			return nil, fmt.Errorf("read %s/%s: %w", collection, id, err)
		}
		out[id] = v
	}
	return out, nil
}

// Clone makes a deep copy of a JSON-serializable value.
func Clone[T any](v T) T {
	var out T
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	if err := json.Unmarshal(b, &out); err != nil {
		panic(err)
	}
	return out
}
