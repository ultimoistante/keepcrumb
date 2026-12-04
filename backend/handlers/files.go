package handlers

import (
	"errors"
	"io/fs"
	"log"
	"os"
	"path/filepath"
)

// removeStoredFiles deletes attachment files. Failures are logged, not fatal:
// the startup sweep (database.SweepOrphanAttachments) removes leftovers.
func removeStoredFiles(dir string, names []string) {
	for _, n := range names {
		if err := os.Remove(filepath.Join(dir, n)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			log.Printf("remove attachment file %s: %v", n, err)
		}
	}
}
