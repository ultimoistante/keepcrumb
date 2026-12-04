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
