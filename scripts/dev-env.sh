#!/usr/bin/env bash
# Sourced by run.sh / reset.sh. Generates development secrets once into
# backend/.dev-secrets (git-ignored by the ".*" rule) and exports them.
# NEVER use this file in production.

_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SECRETS_FILE="$_ROOT/backend/.dev-secrets"

touch "$SECRETS_FILE"
chmod 600 "$SECRETS_FILE"

ensure_secret() {
    grep -q "^$1=" "$SECRETS_FILE" || echo "$1=$(openssl rand -base64 48 | tr -d '\n')" >> "$SECRETS_FILE"
}

ensure_secret JWT_SECRET
ensure_secret VAULT_PEPPER

set -a
# shellcheck disable=SC1090
. "$SECRETS_FILE"
set +a

export COOKIE_SECURE="${COOKIE_SECURE:-false}"
