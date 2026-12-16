package main

/*
#cgo LDFLAGS: -lsqlite3
#include <sqlite3.h>
#include <stdlib.h>
static int bind_str(sqlite3_stmt *s, int i, const char *v, int n) {
	return sqlite3_bind_text(s, i, v, n, SQLITE_TRANSIENT);
}
*/
import "C"

import (
	"errors"
	"fmt"
	"sync"
	"unsafe"
)

// DB is a very small wrapper over the system SQLite library, so the project
// has no third-party Go modules. One connection, guarded by a mutex.
type DB struct {
	mu sync.Mutex
	c  *C.sqlite3
}

func openDB(path string) (*DB, error) {
	p := C.CString(path)
	defer C.free(unsafe.Pointer(p))
	db := &DB{}
	if rc := C.sqlite3_open_v2(p, &db.c, C.SQLITE_OPEN_READWRITE|C.SQLITE_OPEN_CREATE|C.SQLITE_OPEN_FULLMUTEX, nil); rc != C.SQLITE_OK {
		return nil, fmt.Errorf("open database: code %d", int(rc))
	}
	C.sqlite3_busy_timeout(db.c, 5000)
	return db, nil
}

func (db *DB) err() error { return errors.New("sqlite: " + C.GoString(C.sqlite3_errmsg(db.c))) }

// Close releases the SQLite database connection.
func (db *DB) Close() error {
	db.mu.Lock()
	defer db.mu.Unlock()

	if db.c == nil {
		return nil
	}

	rc := C.sqlite3_close_v2(db.c)
	if rc != C.SQLITE_OK {
		return fmt.Errorf("close database: code %d", int(rc))
	}

	db.c = nil
	return nil
}

// Query runs one statement with bound parameters (int, int64 or string).
// Rows hold int64 or string values. changed is the number of rows written.
func (db *DB) Query(sql string, args ...any) (rows [][]any, changed int, err error) {
	db.mu.Lock()
	defer db.mu.Unlock()
	q := C.CString(sql)
	defer C.free(unsafe.Pointer(q))
	var st *C.sqlite3_stmt
	if C.sqlite3_prepare_v2(db.c, q, -1, &st, nil) != C.SQLITE_OK {
		return nil, 0, db.err()
	}
	defer C.sqlite3_finalize(st)
	for i, a := range args {
		n := C.int(i + 1)
		var rc C.int
		switch v := a.(type) {
		case int:
			rc = C.sqlite3_bind_int64(st, n, C.sqlite3_int64(v))
		case int64:
			rc = C.sqlite3_bind_int64(st, n, C.sqlite3_int64(v))
		case string:
			s := C.CString(v)
			rc = C.bind_str(st, n, s, C.int(len(v)))
			C.free(unsafe.Pointer(s))
		default:
			return nil, 0, fmt.Errorf("unsupported type %T", a)
		}
		if rc != C.SQLITE_OK {
			return nil, 0, db.err()
		}
	}
	for {
		switch C.sqlite3_step(st) {
		case C.SQLITE_DONE:
			return rows, int(C.sqlite3_changes(db.c)), nil
		case C.SQLITE_ROW:
			row := make([]any, int(C.sqlite3_column_count(st)))
			for i := range row {
				n := C.int(i)
				if C.sqlite3_column_type(st, n) == C.SQLITE_INTEGER {
					row[i] = int64(C.sqlite3_column_int64(st, n))
				} else {
					p := C.sqlite3_column_text(st, n)
					row[i] = C.GoStringN((*C.char)(unsafe.Pointer(p)), C.sqlite3_column_bytes(st, n))
				}
			}
			rows = append(rows, row)
		default:
			return nil, 0, db.err()
		}
	}
}

func (db *DB) migrate() error {
	for _, s := range []string{
		`PRAGMA journal_mode=WAL`,
		`PRAGMA foreign_keys=ON`,
		`CREATE TABLE IF NOT EXISTS users(id INTEGER PRIMARY KEY, phone TEXT UNIQUE NOT NULL, created INTEGER NOT NULL, ingest_hash TEXT UNIQUE, last_ingest INTEGER NOT NULL DEFAULT 0)`,
		`CREATE TABLE IF NOT EXISTS otps(phone TEXT PRIMARY KEY, hash TEXT NOT NULL, expires INTEGER NOT NULL, tries INTEGER NOT NULL, sent INTEGER NOT NULL, window_start INTEGER NOT NULL, count INTEGER NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS sessions(hash TEXT PRIMARY KEY, user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE, expires INTEGER NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS payments(id INTEGER PRIMARY KEY, user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE, ext TEXT NOT NULL, t INTEGER NOT NULL, paise INTEGER NOT NULL, who TEXT NOT NULL, cat TEXT NOT NULL, source TEXT NOT NULL, no_time INTEGER NOT NULL DEFAULT 0, UNIQUE(user_id, ext))`,
		`CREATE INDEX IF NOT EXISTS payments_time ON payments(user_id, t)`,
	} {
		if _, _, err := db.Query(s); err != nil {
			return err
		}
	}
	// Databases made before faces existed need the column added.
	cols, _, err := db.Query(`SELECT 1 FROM pragma_table_info('users') WHERE name='avatar'`)
	if err != nil || len(cols) > 0 {
		return err
	}
	_, _, err = db.Query(`ALTER TABLE users ADD COLUMN avatar INTEGER NOT NULL DEFAULT -1`)
	return err
}
