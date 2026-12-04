package database

import (
	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"
)

// New opens the SQLite database and applies migrations.
//
//   - WAL lets readers proceed while one writer holds the lock.
//   - _txlock=immediate makes BEGIN take the write lock up front, so two
//     transactions never deadlock trying to upgrade read locks; concurrent
//     writers simply wait up to _busy_timeout.
//   - _foreign_keys is a per-connection pragma; the DSN applies it to every
//     connection in the pool.
func New(path string) (*sqlx.DB, error) {
	dsn := path + "?_journal_mode=WAL&_foreign_keys=on&_busy_timeout=5000&_txlock=immediate&_synchronous=NORMAL"
	db, err := sqlx.Open("sqlite3", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(4)
	db.SetMaxIdleConns(4)
	if err := db.Ping(); err != nil {
		return nil, err
	}
	if err := migrate(db); err != nil {
		return nil, err
	}
	return db, nil
}
