package database

import "github.com/jmoiron/sqlx"

// PurgeExpiredRefreshTokens deletes refresh tokens past their expiry and
// returns how many were removed.
func PurgeExpiredRefreshTokens(db *sqlx.DB) (int64, error) {
	res, err := db.Exec(`DELETE FROM refresh_tokens WHERE expires_at <= strftime('%Y-%m-%dT%H:%M:%SZ','now')`)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
