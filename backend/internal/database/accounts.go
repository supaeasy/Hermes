package database

import (
	"database/sql"
	"errors"
	"strings"
)

// ErrSetupComplete also covers concurrent attempts to claim the first account.
var ErrSetupComplete = errors.New("administrator setup already completed")

// MigrateAccounts adds account storage without changing legacy progress.
func MigrateAccounts(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	_, err = tx.Exec(`
CREATE TABLE IF NOT EXISTS users (
 id TEXT PRIMARY KEY,
 username TEXT NOT NULL UNIQUE COLLATE NOCASE,
 password_hash TEXT NOT NULL,
 role TEXT NOT NULL CHECK(role IN ('admin','reader')),
 disabled INTEGER NOT NULL DEFAULT 0 CHECK(disabled IN (0,1)),
 created_at INTEGER NOT NULL DEFAULT (unixepoch())
);
CREATE TABLE IF NOT EXISTS auth_setup (
 singleton INTEGER PRIMARY KEY CHECK(singleton = 1),
 completed_at INTEGER NOT NULL DEFAULT (unixepoch())
);
CREATE TABLE IF NOT EXISTS sessions (
 token_digest BLOB PRIMARY KEY,
 user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 csrf_digest BLOB NOT NULL,
 created_at INTEGER NOT NULL,
 last_seen INTEGER NOT NULL,
 expires_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_sessions_user ON sessions(user_id);
CREATE INDEX IF NOT EXISTS idx_sessions_expiry ON sessions(expires_at);
CREATE TABLE IF NOT EXISTS user_reading_progress (
 user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 book_id TEXT NOT NULL REFERENCES books(id) ON DELETE CASCADE,
 current_page INTEGER NOT NULL DEFAULT 1 CHECK(current_page >= 1),
 completed INTEGER NOT NULL DEFAULT 0 CHECK(completed IN (0,1)),
 updated_at INTEGER NOT NULL DEFAULT (unixepoch()),
 PRIMARY KEY(user_id,book_id)
);
CREATE INDEX IF NOT EXISTS idx_user_progress_recent
 ON user_reading_progress(user_id, completed, updated_at DESC);
CREATE TABLE IF NOT EXISTS user_favourites (
 user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 book_id TEXT NOT NULL REFERENCES books(id) ON DELETE CASCADE,
 created_at INTEGER NOT NULL DEFAULT (unixepoch()),
 PRIMARY KEY(user_id,book_id)
);
CREATE TABLE IF NOT EXISTS user_preferences (
 user_id TEXT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
 value TEXT NOT NULL DEFAULT '{}',
 updated_at INTEGER NOT NULL DEFAULT (unixepoch())
);
CREATE TABLE IF NOT EXISTS user_avatars (
 user_id TEXT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
 image BLOB NOT NULL CHECK(length(image) <= 262144),
 updated_at INTEGER NOT NULL DEFAULT (unixepoch())
);
`)
	if err != nil {
		return err
	}
	return tx.Commit()
}

// CreateFirstAdministrator consumes setup and copies all legacy progress atomically.
// Authentication of the trusted setup mechanism belongs to the caller.
func CreateFirstAdministrator(db *sql.DB, id, username, passwordHash string) error {
	if id == "" || strings.TrimSpace(username) == "" || passwordHash == "" {
		return errors.New("invalid administrator")
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.Exec(`INSERT INTO auth_setup(singleton) VALUES(1) ON CONFLICT DO NOTHING`)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return ErrSetupComplete
	}
	_, err = tx.Exec(`INSERT INTO users(id,username,password_hash,role) VALUES(?,?,?,'admin')`, id, username, passwordHash)
	if err != nil {
		return err
	}
	_, err = tx.Exec(`INSERT INTO user_reading_progress(user_id,book_id,current_page,completed,updated_at)
 SELECT ?,book_id,current_page,completed,updated_at FROM reading_progress`, id)
	if err != nil {
		return err
	}
	return tx.Commit()
}
