package vault

import (
	"context"

	"keepcrumb/backend/utils"
)

// Migrate converts a legacy (v1) vault, whose notes were encrypted with keys
// derived directly from the PIN or the password, to the DEK scheme.
//
// Every legacy credential the user configured must be supplied, because each
// note may be encrypted under either of them. Notes that neither credential
// decrypts (orphaned by the old SetupVault bug) block the migration unless
// force is true; with force they are left untouched (enc_version=1).
// It returns the number of such unreadable notes.
func (s *Service) Migrate(ctx context.Context, userID, pin, password string, force bool) (int, error) {
	defer s.lockUser(userID)()
	st, err := s.load(userID)
	if err != nil {
		return 0, err
	}
	if !st.legacy() {
		return 0, ErrNotLegacy
	}
	if until, locked := st.lockedUntil(s.now()); locked {
		return 0, &LockedError{Until: until}
	}

	creds := map[CredType]string{}
	if st.LegacyPinHash != nil {
		if pin == "" || !utils.CheckPassword(pin, *st.LegacyPinHash) {
			return 0, s.registerFailure(userID, st.FailedAttempts+1)
		}
		creds[PIN] = pin
	}
	if st.LegacyPassHash != nil {
		if password == "" || !utils.CheckPassword(password, *st.LegacyPassHash) {
			return 0, s.registerFailure(userID, st.FailedAttempts+1)
		}
		creds[Password] = password
	}
	if len(creds) == 0 {
		return 0, ErrNotLegacy
	}

	legacyKeys := make([][]byte, 0, len(creds))
	for _, c := range creds {
		k, err := utils.DeriveKey(c, *st.LegacySalt)
		if err != nil {
			return 0, err
		}
		legacyKeys = append(legacyKeys, k)
	}

	var notes []struct {
		ID        string  `db:"id"`
		Body      string  `db:"body"`
		BodyNonce *string `db:"body_nonce"`
	}
	if err := s.db.Select(&notes,
		`SELECT id, body, body_nonce FROM notes WHERE user_id=? AND is_secret=1 AND enc_version=1`, userID,
	); err != nil {
		return 0, err
	}

	dek, err := NewDEK()
	if err != nil {
		return 0, err
	}

	type noteUpdate struct {
		id, body string
		nonce    *string
	}
	var updates []noteUpdate
	unreadable := 0
	for _, n := range notes {
		if n.BodyNonce == nil { // empty secret note
			updates = append(updates, noteUpdate{id: n.ID})
			continue
		}
		plain, ok := "", false
		for _, k := range legacyKeys {
			if p, err := utils.DecryptBodyWithKey(n.Body, *n.BodyNonce, k); err == nil {
				plain, ok = p, true
				break
			}
		}
		if !ok {
			unreadable++
			continue
		}
		ct, nonce, err := utils.EncryptBodyWithKey(plain, dek)
		if err != nil {
			return 0, err
		}
		updates = append(updates, noteUpdate{id: n.ID, body: ct, nonce: &nonce})
	}
	if unreadable > 0 && !force {
		return unreadable, ErrUndecryptable
	}

	type slot struct{ salt, wrapped string }
	slots := map[CredType]slot{}
	for t, c := range creds {
		salt, wrapped, err := s.wrapFor(ctx, c, dek)
		if err != nil {
			return 0, err
		}
		slots[t] = slot{salt, wrapped}
	}

	tx, err := s.db.Beginx()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback() //nolint:errcheck

	for _, u := range updates {
		// updated_at deliberately untouched: migration must not reorder notes.
		if _, err := tx.Exec(
			`UPDATE notes SET body=?, body_nonce=?, enc_version=2 WHERE id=? AND user_id=?`,
			u.body, u.nonce, u.id, userID,
		); err != nil {
			return 0, err
		}
	}
	for t, sl := range slots {
		if err := s.storeSlot(tx, userID, t, sl.salt, sl.wrapped); err != nil {
			return 0, err
		}
	}
	if _, err := tx.Exec(
		`UPDATE users SET vault_salt=NULL, vault_pin_hash=NULL, vault_pass_hash=NULL,
		        vault_failed_attempts=0, vault_locked_until=NULL WHERE id=?`, userID,
	); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return unreadable, nil
}
