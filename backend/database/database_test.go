package database

import (
	"context"
	"fmt"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestReadsAreNotBlockedByAnOpenWriteTransaction(t *testing.T) {
	db, err := New(filepath.Join(t.TempDir(), "c.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	tx, err := db.Beginx()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`INSERT INTO settings (key, value) VALUES ('k','v')`); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	var n int
	if err := db.GetContext(ctx, &n, `SELECT COUNT(*) FROM settings`); err != nil {
		t.Fatalf("read blocked by open write tx: %v", err)
	}
}

func TestConcurrentWritersDoNotFail(t *testing.T) {
	db, err := New(filepath.Join(t.TempDir(), "w.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	var wg sync.WaitGroup
	errs := make(chan error, 8*50)
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for i := 0; i < 50; i++ {
				tx, err := db.Beginx()
				if err != nil {
					errs <- err
					return
				}
				if _, err := tx.Exec(`INSERT INTO settings (key, value) VALUES (?, 'v')`, fmt.Sprintf("k-%d-%d", g, i)); err != nil {
					tx.Rollback()
					errs <- err
					return
				}
				if err := tx.Commit(); err != nil {
					errs <- err
					return
				}
				var n int
				if err := db.Get(&n, `SELECT COUNT(*) FROM settings`); err != nil {
					errs <- err
					return
				}
			}
		}(g)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent write failed: %v", err)
	}
}
