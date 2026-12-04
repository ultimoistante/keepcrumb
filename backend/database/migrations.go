package database

import (
	"fmt"

	"github.com/jmoiron/sqlx"
)

const schemaV2 = `
ALTER TABLE users ADD COLUMN vault_pin_salt TEXT;
ALTER TABLE users ADD COLUMN vault_pin_dek TEXT;
ALTER TABLE users ADD COLUMN vault_pass_salt TEXT;
ALTER TABLE users ADD COLUMN vault_pass_dek TEXT;
ALTER TABLE users ADD COLUMN vault_failed_attempts INTEGER NOT NULL DEFAULT 0;
ALTER TABLE users ADD COLUMN vault_locked_until TEXT;
ALTER TABLE notes ADD COLUMN enc_version INTEGER NOT NULL DEFAULT 1;
`

const schemaV3 = `
CREATE INDEX IF NOT EXISTS idx_notes_user_order ON notes(user_id, is_pinned DESC, updated_at DESC);
DROP INDEX IF EXISTS idx_notes_user;      -- prefix of idx_notes_user_order
DROP INDEX IF EXISTS idx_note_tags_note;  -- prefix of the (note_id, tag_id) primary key
DROP INDEX IF EXISTS idx_tags_user;       -- prefix of idx_tags_user_name (user_id, name)
`

// v4 drops the vault PIN and the v1 vault format. Secret notes that only those
// could open stay in the table, unreadable, and are marked enc_version=1 so that
// opening one reports why. Users left without a vault also lose their lockout,
// so they can create a new one cleanly.
const schemaV4 = `
UPDATE notes SET enc_version=1 WHERE is_secret=1 AND user_id IN (SELECT id FROM users WHERE vault_pass_dek IS NULL);
UPDATE users SET vault_failed_attempts=0, vault_locked_until=NULL WHERE vault_pass_dek IS NULL;
ALTER TABLE users DROP COLUMN vault_pin_salt;
ALTER TABLE users DROP COLUMN vault_pin_dek;
ALTER TABLE users DROP COLUMN vault_pin_hash;
ALTER TABLE users DROP COLUMN vault_pass_hash;
ALTER TABLE users DROP COLUMN vault_salt;
`

const schemaV5 = `
ALTER TABLE notes ADD COLUMN background TEXT NOT NULL DEFAULT '';
`

// migrations[i] brings the schema from version i to i+1. Append only:
// never edit or reorder an entry that has been released.
var migrations = []string{
	schemaV1, // v1: initial schema (idempotent, so legacy DBs at version 0 upgrade cleanly)
	schemaV2, // v2: vault envelope encryption
	schemaV3, // v3: list index, drop redundant indexes
	schemaV4, // v4: password-only vault
	schemaV5, // v5: note background pattern
}

func migrate(db *sqlx.DB) error {
	var version int
	if err := db.Get(&version, `PRAGMA user_version`); err != nil {
		return fmt.Errorf("read user_version: %w", err)
	}
	for i := version; i < len(migrations); i++ {
		tx, err := db.Beginx()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(migrations[i]); err != nil {
			tx.Rollback()
			return fmt.Errorf("migration %d: %w", i+1, err)
		}
		// PRAGMA user_version is transactional in SQLite.
		if _, err := tx.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, i+1)); err != nil {
			tx.Rollback()
			return fmt.Errorf("set user_version %d: %w", i+1, err)
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

const schemaV1 = `
CREATE TABLE IF NOT EXISTS settings (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS users (
    id              TEXT PRIMARY KEY,
    username        TEXT NOT NULL UNIQUE COLLATE NOCASE,
    email           TEXT NOT NULL UNIQUE COLLATE NOCASE,
    password_hash   TEXT NOT NULL,
    is_admin        INTEGER NOT NULL DEFAULT 0,
    -- Vault credentials for secret notes (separate from login)
    vault_pin_hash  TEXT,           -- bcrypt hash of the numeric PIN (4-8 digits)
    vault_pass_hash TEXT,           -- bcrypt hash of a longer vault password
    vault_salt      TEXT,           -- random salt used to derive AES key from vault credential
    created_at      DATETIME NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    updated_at      DATETIME NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);

CREATE TABLE IF NOT EXISTS refresh_tokens (
    id         TEXT PRIMARY KEY,
    user_id    TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash TEXT NOT NULL UNIQUE,
    expires_at DATETIME NOT NULL,
    created_at DATETIME NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);
CREATE INDEX IF NOT EXISTS idx_refresh_tokens_user ON refresh_tokens(user_id);

CREATE TABLE IF NOT EXISTS notes (
    id          TEXT PRIMARY KEY,
    user_id     TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    title       TEXT NOT NULL DEFAULT '',
    -- For plain notes: clear-text content (markdown or tiptap JSON)
    -- For secret notes: AES-256-GCM encrypted, base64-encoded
    body        TEXT NOT NULL DEFAULT '',
    is_secret   INTEGER NOT NULL DEFAULT 0,
    -- nonce used for AES-GCM (only for secret notes), base64-encoded
    body_nonce  TEXT,
    is_pinned   INTEGER NOT NULL DEFAULT 0,
    color       TEXT NOT NULL DEFAULT '',
    created_at  DATETIME NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    updated_at  DATETIME NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);
CREATE INDEX IF NOT EXISTS idx_notes_user ON notes(user_id);

CREATE TABLE IF NOT EXISTS attachments (
    id             TEXT PRIMARY KEY,
    note_id        TEXT NOT NULL REFERENCES notes(id) ON DELETE CASCADE,
    user_id        TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    stored_name    TEXT NOT NULL UNIQUE,
    original_name  TEXT NOT NULL,
    mime_type      TEXT NOT NULL DEFAULT 'application/octet-stream',
    size           INTEGER NOT NULL DEFAULT 0,
    created_at     DATETIME NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);
CREATE INDEX IF NOT EXISTS idx_attachments_note ON attachments(note_id);
CREATE INDEX IF NOT EXISTS idx_attachments_user ON attachments(user_id);

CREATE TABLE IF NOT EXISTS tags (
    id         TEXT PRIMARY KEY,
    user_id    TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name       TEXT NOT NULL,
    emoji      TEXT NOT NULL DEFAULT '',
    created_at DATETIME NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_tags_user_name ON tags(user_id, name);
CREATE INDEX IF NOT EXISTS idx_tags_user ON tags(user_id);

CREATE TABLE IF NOT EXISTS note_tags (
    note_id TEXT NOT NULL REFERENCES notes(id) ON DELETE CASCADE,
    tag_id  TEXT NOT NULL REFERENCES tags(id)  ON DELETE CASCADE,
    PRIMARY KEY (note_id, tag_id)
);
CREATE INDEX IF NOT EXISTS idx_note_tags_note ON note_tags(note_id);
CREATE INDEX IF NOT EXISTS idx_note_tags_tag  ON note_tags(tag_id);
`
