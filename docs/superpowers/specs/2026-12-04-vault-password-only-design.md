# Vault with a password only — design

Date: 2026-12-04. Status: approved by the user.

## Goal
Secret notes use a single vault password. The PIN, and the legacy v1 vault format, are removed.

## Decision on existing data
Clean removal, no conversion. Users with a password keep full access. Secret notes of users with
only a PIN, or still on the v1 format, become permanently unreadable; they stay listed and can be
deleted, and the user can create a new vault. The only way back is the database backup taken before
the upgrade, used with the previous version.

## Changes
- One credential per vault; minimum length 6 characters.
- API: `POST /api/auth/vault {password}`; `PATCH /api/auth/vault {old_password, new_password}`;
  `POST /api/auth/vault/migrate` removed. The profile exposes only `has_vault`.
- Database migration v4 drops `vault_pin_salt`, `vault_pin_dek`, `vault_pin_hash`,
  `vault_pass_hash`, `vault_salt`, and clears the lockout of users left without a vault.
- Unchanged: envelope encryption, pepper, lockout, note unlock (`credential` field).
- Web and mobile clients updated. Installed mobile apps must be rebuilt.

## Plan (test first; one commit per step)
1. Backend: tests for password-only vault and migration v4, then implementation.
2. Web client.
3. Mobile client.
4. README.
5. Verification: all tests, svelte-check, headless browser flows.
