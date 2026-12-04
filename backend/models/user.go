package models

import "time"

type User struct {
	ID                  string    `db:"id"              json:"id"`
	Username            string    `db:"username"        json:"username"`
	Email               string    `db:"email"           json:"email"`
	PasswordHash        string    `db:"password_hash"   json:"-"`
	IsAdmin             bool      `db:"is_admin"        json:"is_admin"`
	VaultPinHash        *string   `db:"vault_pin_hash"  json:"-"`
	VaultPassHash       *string   `db:"vault_pass_hash" json:"-"`
	VaultSalt           *string   `db:"vault_salt"      json:"-"`
	VaultPinSalt        *string   `db:"vault_pin_salt"        json:"-"`
	VaultPinDEK         *string   `db:"vault_pin_dek"         json:"-"`
	VaultPassSalt       *string   `db:"vault_pass_salt"       json:"-"`
	VaultPassDEK        *string   `db:"vault_pass_dek"        json:"-"`
	VaultFailedAttempts int       `db:"vault_failed_attempts" json:"-"`
	VaultLockedUntil    *string   `db:"vault_locked_until"    json:"-"`
	CreatedAt           time.Time `db:"created_at"      json:"created_at"`
	UpdatedAt           time.Time `db:"updated_at"      json:"updated_at"`
}

type UserPublic struct {
	ID                  string    `json:"id"`
	Username            string    `json:"username"`
	Email               string    `json:"email"`
	IsAdmin             bool      `json:"is_admin"`
	HasVault            bool      `json:"has_vault"`
	VaultHasPIN         bool      `json:"vault_has_pin"`
	VaultHasPassword    bool      `json:"vault_has_password"`
	VaultNeedsMigration bool      `json:"vault_needs_migration"`
	CreatedAt           time.Time `json:"created_at"`
}

func (u *User) Public() UserPublic {
	v2 := u.VaultPinDEK != nil || u.VaultPassDEK != nil
	legacy := !v2 && u.VaultSalt != nil
	return UserPublic{
		ID:                  u.ID,
		Username:            u.Username,
		Email:               u.Email,
		IsAdmin:             u.IsAdmin,
		HasVault:            v2 || legacy,
		VaultHasPIN:         u.VaultPinDEK != nil || (legacy && u.VaultPinHash != nil),
		VaultHasPassword:    u.VaultPassDEK != nil || (legacy && u.VaultPassHash != nil),
		VaultNeedsMigration: legacy,
		CreatedAt:           u.CreatedAt,
	}
}
