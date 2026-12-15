package runtime

import (
	"context"
	"testing"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/platform/keyvault"
)

type stubBYOKStore struct {
	Store
	ct string
}

func (s stubBYOKStore) GetBYOKCiphertext(_ context.Context, _ contracts.TenantID, _ string) (string, bool, error) {
	if s.ct == "" {
		return "", false, nil
	}
	return s.ct, true, nil
}

func TestResolveTenantBYOKKeyMultiVersionKEK(t *testing.T) {
	kekV1 := "12345678901234567890123456789012"
	kekV2 := "abcdefghijklmnopqrstuvwxyz123456"
	ringV1, err := keyvault.NewKeyRing(1, map[int]string{1: kekV1})
	if err != nil {
		t.Fatalf("ringV1: %v", err)
	}
	aad := keyvault.BuildAAD("acme", "gateway", "byok")
	ct, err := ringV1.Encrypt("sk-tenant-secret-001", aad)
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	env := map[string]string{
		"EAIS_BYOK_KEK":    kekV1,
		"EAIS_BYOK_KEK_V2": kekV2,
	}
	got, found, err := ResolveTenantBYOKKey(context.Background(), stubBYOKStore{ct: ct}, "acme", "gateway", func(k string) string { return env[k] })
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if !found || got != "sk-tenant-secret-001" {
		t.Fatalf("unexpected resolved key: found=%v got=%q", found, got)
	}
}
