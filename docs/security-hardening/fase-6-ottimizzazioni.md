# Fase 6 — Ottimizzazioni

> **Per chi esegue con agenti:** SUB-SKILL RICHIESTA: usare superpowers:subagent-driven-development (consigliato) o superpowers:executing-plans. Step con checkbox (`- [ ]`).

**Obiettivo:** ottimizzazioni a basso rischio su SQLite.
- Letture concorrenti invece di una sola connessione globale: oggi una transazione lunga, per esempio la migrazione del vault, blocca anche le letture degli altri utenti.
- Una query della lista note che usa un indice al posto di `GROUP BY` + ordinamento in tabella temporanea.
- Rimozione degli indici ridondanti.

**Architettura:** pool di connessioni (`SetMaxOpenConns(4)`) in WAL, con `_txlock=immediate`: ogni transazione prende subito il lock di scrittura, così si evitano i deadlock da upgrade del lock, e gli scrittori concorrenti attendono `busy_timeout`. Migrazione v3 per gli indici. `attachment_count` diventa una subquery correlata.

**Prerequisiti:** Fasi 1–4 completate. La Fase 6 usa la colonna `enc_version` della Fase 3.

**Comando di test (`TEST`):**

```bash
cd backend && CGO_CFLAGS="-Wno-discarded-qualifiers" go test ./... 2>&1 | grep -v -E 'sqlite3-binding|warning:|^\s*[0-9]+ \||\^~'
```

---

## Mappa dei file

| File | Azione | Responsabilità |
|------|--------|----------------|
| `backend/database/database.go` | Modify | Pool e DSN |
| `backend/database/database_test.go` | Create | Test di concorrenza |
| `backend/database/migrations.go` | Modify | Migrazione v3 (indici) |
| `backend/handlers/notes.go` | Modify | Query senza `GROUP BY`, come costanti |
| `backend/handlers/notes_query_test.go` | Create | Test sul piano di esecuzione |

---

### Task 6.1: Pool SQLite con letture concorrenti

**Files:**
- Modify: `backend/database/database.go`
- Test: `backend/database/database_test.go`

- [ ] **Step 1: Scrivere i test che falliscono** `backend/database/database_test.go`

```go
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
```

- [ ] **Step 2: Eseguire per vederli fallire**

Run: `cd backend && CGO_CFLAGS="-Wno-discarded-qualifiers" go test ./database/ -run 'Reads|Writers' 2>&1 | grep -E 'blocked|failed|ok|FAIL'`
Expected: FAIL `read blocked by open write tx: context deadline exceeded`: con una sola connessione, la lettura aspetta la transazione.

- [ ] **Step 3: Implementare** `backend/database/database.go`

```go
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
```

`_synchronous=NORMAL` in WAL è sicuro contro i crash dell'applicazione. In caso di crash del sistema operativo si possono perdere al più le ultime transazioni, non si corrompe il DB. È il compromesso standard per WAL.

- [ ] **Step 4: Eseguire tutti i test con il race detector**

Run: `cd backend && CGO_CFLAGS="-Wno-discarded-qualifiers" go test -race -count=3 ./... 2>&1 | grep -E '^(ok|FAIL|---)'`
Expected: tutti `ok`, tre volte. Fare attenzione a `database is locked` nei test delle fasi precedenti, in particolare `TestRefreshConcurrentReuseOnlyOneWins` e i test di lockout del vault: non devono comparire.

- [ ] **Step 5: Commit**

```bash
git add backend/database
git commit -m "perf(db): connection pool with WAL readers and immediate write transactions"
```

---

### Task 6.2: Lista note indicizzata e indici ridondanti

Oggi `List` fa `LEFT JOIN attachments … GROUP BY n.id ORDER BY …`: SQLite raggruppa e poi ordina in una tabella temporanea. Con una subquery correlata e un indice `(user_id, is_pinned DESC, updated_at DESC)`, le righe escono già ordinate dall'indice.

**Files:**
- Modify: `backend/database/migrations.go`
- Modify: `backend/handlers/notes.go`
- Test: `backend/handlers/notes_query_test.go`

- [ ] **Step 1: Scrivere il test che fallisce** `backend/handlers/notes_query_test.go`

```go
package handlers

import (
	"path/filepath"
	"strings"
	"testing"

	"keepcrumb/backend/database"
)

func TestListNotesQueryUsesIndexWithoutTempSort(t *testing.T) {
	db, err := database.New(filepath.Join(t.TempDir(), "q.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	rows, err := db.Queryx(`EXPLAIN QUERY PLAN `+listNotesQuery, "u1")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var plan []string
	for rows.Next() {
		var id, parent, notused int
		var detail string
		if err := rows.Scan(&id, &parent, &notused, &detail); err != nil {
			t.Fatal(err)
		}
		plan = append(plan, detail)
	}
	joined := strings.Join(plan, " | ")
	if !strings.Contains(joined, "idx_notes_user_order") {
		t.Fatalf("index not used: %s", joined)
	}
	if strings.Contains(joined, "TEMP B-TREE") {
		t.Fatalf("temporary sort still present: %s", joined)
	}
}
```

- [ ] **Step 2: Eseguire per vederlo fallire**

Run: `cd backend && CGO_CFLAGS="-Wno-discarded-qualifiers" go test ./handlers/ 2>&1 | grep -E 'undefined|ok|FAIL'`
Expected: `undefined: listNotesQuery`.

- [ ] **Step 3: Migrazione v3**

In `backend/database/migrations.go`:

```go
const schemaV3 = `
CREATE INDEX IF NOT EXISTS idx_notes_user_order ON notes(user_id, is_pinned DESC, updated_at DESC);
DROP INDEX IF EXISTS idx_notes_user;      -- prefix of idx_notes_user_order
DROP INDEX IF EXISTS idx_note_tags_note;  -- prefix of the (note_id, tag_id) primary key
DROP INDEX IF EXISTS idx_tags_user;       -- prefix of idx_tags_user_name (user_id, name)
`
```

e nella lista:

```go
var migrations = []string{
	schemaV1, // v1: initial schema
	schemaV2, // v2: vault envelope encryption
	schemaV3, // v3: list index, drop redundant indexes
}
```

- [ ] **Step 4: Query come costanti in `backend/handlers/notes.go`**

Aggiungere in testa al file, dopo gli import:

```go
// noteColumns is shared by every query that loads a models.Note.
// attachment_count is a correlated subquery (uses idx_attachments_note),
// so no GROUP BY is needed and the ORDER BY can be served by an index.
const noteColumns = `n.id, n.user_id, n.title, n.body, n.is_secret, n.body_nonce, n.enc_version,
	n.is_pinned, n.color, n.created_at, n.updated_at,
	(SELECT COUNT(*) FROM attachments a WHERE a.note_id = n.id) AS attachment_count`

const listNotesQuery = `SELECT ` + noteColumns + `
	FROM notes n
	WHERE n.user_id=?
	ORDER BY n.is_pinned DESC, n.updated_at DESC`

const getNoteQuery = `SELECT ` + noteColumns + `
	FROM notes n
	WHERE n.id=? AND n.user_id=?`
```

In `List` sostituire la query letterale con `listNotesQuery`:

```go
	if err := h.db.Select(&notes, listNotesQuery, userID); err != nil {
```

In `getNote` sostituire il corpo con:

```go
func (h *NotesHandler) getNote(noteID, userID string) (*models.Note, error) {
	var note models.Note
	err := h.db.Get(&note, getNoteQuery, noteID, userID)
	return &note, err
}
```

- [ ] **Step 5: Eseguire tutti i test**

Run: `TEST`
Expected: tutti `ok`, compreso `TestListNotesQueryUsesIndexWithoutTempSort`.

- [ ] **Step 6: Verifica sul DB di sviluppo** (copia)

```bash
cp backend/keepcrumb.db /tmp/opt-check.db
cd backend && CGO_CFLAGS="-Wno-discarded-qualifiers" go build -o /tmp/opt-bin . && cd ..
. scripts/dev-env.sh
DB_PATH=/tmp/opt-check.db PORT=18081 /tmp/opt-bin & PID=$!; sleep 2; kill $PID
sqlite3 /tmp/opt-check.db "PRAGMA user_version; SELECT name FROM sqlite_master WHERE type='index' AND name LIKE 'idx_%' ORDER BY name;"
```

Expected: `3`, poi la lista degli indici con `idx_notes_user_order` e **senza** `idx_notes_user`, `idx_note_tags_note`, `idx_tags_user`.

- [ ] **Step 7: Commit**

```bash
git add backend/database/migrations.go backend/handlers/notes.go backend/handlers/notes_query_test.go
git commit -m "perf(notes): index-ordered list query; drop redundant indexes"
```

---

## Verifica di fine fase

- [ ] `cd backend && CGO_CFLAGS="-Wno-discarded-qualifiers" go test -race ./...`: tutto verde.
- [ ] `./restart.sh`: la lista note mostra prima le note fissate, poi le altre per data di modifica, con il conteggio degli allegati corretto.
- [ ] Opzionale, misura prima/dopo con molte note (per esempio 5.000 create via script): `curl -s -o /dev/null -w '%{time_total}\n' -H "Authorization: Bearer $TOKEN" http://localhost:8080/api/notes`.
