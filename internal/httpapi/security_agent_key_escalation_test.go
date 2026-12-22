package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/luannt2002/eais/core/auth"
	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/core/policy"
	storecontracts "github.com/luannt2002/eais/internal/store/contracts"
	"github.com/luannt2002/eais/observability/traces"
)

type g5KeyStore struct {
	*memStore
	kmu     sync.Mutex
	keys    map[string]contracts.Principal
	creates int
	revokes int
	revoked map[string]bool
}

func (k *g5KeyStore) CreateAgentKey(context.Context, contracts.TenantID, string, string, []string) (storecontracts.CreatedAgentKey, error) {
	k.kmu.Lock()
	defer k.kmu.Unlock()
	k.creates++
	return storecontracts.CreatedAgentKey{}, nil
}

func (k *g5KeyStore) ListAgentKeys(_ context.Context, tid contracts.TenantID) ([]storecontracts.AgentKeyMeta, error) {
	k.kmu.Lock()
	defer k.kmu.Unlock()
	out := []storecontracts.AgentKeyMeta{}
	for raw, p := range k.keys {
		if p.TenantID == tid {
			out = append(out, storecontracts.AgentKeyMeta{ID: p.ActedBy.DelegationID, TenantID: tid, KeyPrefix: raw[:12], Scopes: p.ActedBy.Scopes})
		}
	}
	return out, nil
}

func (k *g5KeyStore) RevokeAgentKey(_ context.Context, tid contracts.TenantID, id string) (int64, error) {
	k.kmu.Lock()
	defer k.kmu.Unlock()
	k.revokes++
	for raw, p := range k.keys {
		if p.TenantID == tid && p.ActedBy.DelegationID == id && !k.revoked[raw] {
			k.revoked[raw] = true
			return 1, nil
		}
	}
	return 0, nil
}

func (k *g5KeyStore) AuthenticateAgentKey(_ context.Context, raw string) (contracts.Principal, error) {
	k.kmu.Lock()
	defer k.kmu.Unlock()
	p, ok := k.keys[raw]
	if !ok || k.revoked[raw] {
		return contracts.Principal{}, auth.ErrUnauthenticated
	}
	return p, nil
}

func (k *g5KeyStore) mutations() (int, int) {
	k.kmu.Lock()
	defer k.kmu.Unlock()
	return k.creates, k.revokes
}

type g5Fixture struct {
	ts *httptest.Server
	st *g5KeyStore
}

func g5Do(t *testing.T, f g5Fixture, method, path, token, body string, hdr map[string]string) (int, string) {
	t.Helper()
	req, err := http.NewRequest(method, f.ts.URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b)
}

func g5Agent(tenant, sub, keyID string) contracts.Principal {
	return contracts.Principal{
		ID: sub, TenantID: contracts.TenantID(tenant), Kind: contracts.PrincipalUser, Roles: []string{"admin"},
		ActedBy: &contracts.Actor{ID: "apikey:" + keyID, Kind: contracts.PrincipalAgent, DelegationID: keyID, Scopes: []string{"sql.read"}},
	}
}

func g5Build(t *testing.T) g5Fixture {
	t.Helper()
	st := &g5KeyStore{memStore: newMemStore(), revoked: map[string]bool{}, keys: map[string]contracts.Principal{
		"eais_ak_tenantA_sqlread": g5Agent("tenant-alpha", "u-admin-a", "key-a"),
		"eais_ak_tenantB_sqlread": g5Agent("tenant-beta", "u-admin-b", "key-b"),
	}}
	mk := func(id string) *g5KeyStore { return st }
	_ = mk
	appA := buildMinimalTenantApp(t, "tenant-alpha", st.memStore)
	appB := buildMinimalTenantApp(t, "tenant-beta", st.memStore)
	for _, a := range []interface{ SetStore(any) }{} {
		_ = a
	}
	appA.Store, appB.Store = st, st
	caps := []string{policy.CapMetricsRead, policy.CapMembersManage, policy.CapAgentsManage, policy.CapWorkspacesManage, policy.CapRBACManage}
	pol := policy.New(map[string]policy.RoleDef{
		"admin":  {Capabilities: caps, Scope: policy.ScopeAll, Level: 100},
		"member": {Capabilities: []string{"knowledge.read"}, Scope: policy.ScopeAttribute, Level: 10},
	})
	appA.RT.Policy, appB.RT.Policy = pol, pol
	human := func(id, tenant, role string) contracts.Principal {
		return contracts.Principal{ID: id, TenantID: contracts.TenantID(tenant), Kind: contracts.PrincipalUser, Roles: []string{role}}
	}
	srv := newServer(appA, map[string]contracts.Principal{
		"tok-admin-a":  human("u-admin-a", "tenant-alpha", "admin"),
		"tok-member-a": human("u-member-a", "tenant-alpha", "member"),
		"tok-admin-b":  human("u-admin-b", "tenant-beta", "admin"),
		"tok-member-b": human("u-member-b", "tenant-beta", "member"),
	}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err := srv.tenants.Register(appB); err != nil {
		t.Fatal(err)
	}
	srv.authenticator = wrapAgentKeyAuth(st, srv.authenticator)
	ts := httptest.NewServer(srv.handler())
	t.Cleanup(ts.Close)
	return g5Fixture{ts: ts, st: st}
}

func g5ErrBody(t *testing.T, body string) (string, string) {
	t.Helper()
	var e struct {
		Error string `json:"error"`
		Fault string `json:"fault"`
	}
	if err := json.Unmarshal([]byte(body), &e); err != nil {
		t.Fatalf("not JSON error body: %q", body)
	}
	return e.Error, e.Fault
}

var _ = traces.Sanitize
