package server_test

import (
	"net/http"
	"testing"

	"migajas/backend/internal/testenv"
)

type meResp struct {
	HasVault            bool `json:"has_vault"`
	VaultHasPIN         bool `json:"vault_has_pin"`
	VaultHasPassword    bool `json:"vault_has_password"`
	VaultNeedsMigration bool `json:"vault_needs_migration"`
}

func getMe(env *testenv.Env, s testenv.Session) meResp {
	resp := env.Do("GET", "/api/auth/me", nil, testenv.WithToken(s.AccessToken))
	env.ExpectStatus(resp, http.StatusOK)
	return testenv.Decode[meResp](env.T, resp)
}

func TestMeExposesVaultFlags(t *testing.T) {
	env := testenv.New(t)
	s := env.SetupAdmin()
	if me := getMe(env, s); me.HasVault || me.VaultHasPIN || me.VaultNeedsMigration {
		t.Fatalf("fresh user: %+v", me)
	}
}
