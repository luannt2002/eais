package runtime

import (
	"context"
	"errors"
	"os"
	"strings"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/platform/keyvault"
)

type byokCipherStore interface {
	GetBYOKCiphertext(ctx context.Context, tenantID contracts.TenantID, provider string) (string, bool, error)
}

func byokKeyRing(getenv func(string) string) (*keyvault.KeyRing, error) {
	if getenv == nil {
		getenv = os.Getenv
	}
	v1 := strings.TrimSpace(getenv("EAIS_BYOK_KEK"))
	v2 := strings.TrimSpace(getenv("EAIS_BYOK_KEK_V2"))
	keys := map[int]string{}
	active := 0
	if len(v1) >= 32 {
		keys[1] = v1
		active = 1
	}
	if len(v2) >= 32 {
		keys[2] = v2
		active = 2
	}
	if active == 0 {
		return nil, errors.New("EAIS_BYOK_KEK chưa được cấu hình (>= 32 ký tự)")
	}
	return keyvault.NewKeyRing(active, keys)
}

func ResolveTenantBYOKKey(ctx context.Context, st Store, tenantID contracts.TenantID, provider string, getenv func(string) string) (string, bool, error) {
	bs, ok := any(st).(byokCipherStore)
	if !ok || bs == nil {
		return "", false, nil
	}
	prov := strings.ToLower(strings.TrimSpace(provider))
	if prov == "" {
		return "", false, nil
	}
	ct, found, err := bs.GetBYOKCiphertext(ctx, tenantID, prov)
	if err != nil || !found {
		return "", found, err
	}
	ring, err := byokKeyRing(getenv)
	if err != nil {
		return "", false, err
	}
	aad := keyvault.BuildAAD(string(tenantID), prov, "byok")
	pt, err := ring.Decrypt(ct, aad)
	if err != nil {
		return "", false, err
	}
	key := strings.TrimSpace(pt)
	return key, key != "", nil
}
