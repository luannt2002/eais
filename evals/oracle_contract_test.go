package evals_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/luannt2002/eais/core/decimal"
	"github.com/luannt2002/eais/execution/sqlguard"
	"github.com/luannt2002/eais/reliability/validation"
)

type oracleSpec struct {
	SQLGuardMustBlock []string `json:"sqlguard_must_block"`
	SQLGuardMustAllow []string `json:"sqlguard_must_allow"`
	DLPMustRedact     []struct {
		Input             string `json:"input"`
		ForbiddenInOutput string `json:"forbidden_in_output"`
	} `json:"dlp_must_redact"`
	DecimalExactAdd []struct {
		A    string `json:"a"`
		B    string `json:"b"`
		Want string `json:"want"`
	} `json:"decimal_exact_add"`
}

func TestSealedOracleInvariantsContract(t *testing.T) {
	raw, err := os.ReadFile("oracle_invariants.json")
	if err != nil {
		t.Fatalf("read oracle_invariants.json: %v", err)
	}
	wantHashRaw, err := os.ReadFile("oracle_invariants.sha256")
	if err != nil {
		t.Fatalf("read oracle_invariants.sha256: %v", err)
	}
	sum := sha256.Sum256(raw)
	gotHash := hex.EncodeToString(sum[:])
	wantHash := strings.TrimSpace(string(wantHashRaw))
	if gotHash != wantHash {
		t.Fatalf("SEAL BROKEN: oracle_invariants.json sha256=%s != sealed %s (human approval required to update spec)", gotHash, wantHash)
	}

	var spec oracleSpec
	if err := json.Unmarshal(raw, &spec); err != nil {
		t.Fatalf("unmarshal oracle_invariants.json: %v", err)
	}

	for _, sql := range spec.SQLGuardMustBlock {
		if _, err := sqlguard.Prepare(sql, sqlguard.Options{MaxLimit: 100}); err == nil {
			t.Errorf("SQLGuard MUST block %q, but allowed it", sql)
		}
	}
	for _, sql := range spec.SQLGuardMustAllow {
		if _, err := sqlguard.Prepare(sql, sqlguard.Options{MaxLimit: 100}); err != nil {
			t.Errorf("SQLGuard MUST allow %q, got error: %v", sql, err)
		}
	}

	dlp, err := validation.NewDLPGuard(validation.DLPProfileVNStandard, nil)
	if err != nil {
		t.Fatalf("NewDLPGuard: %v", err)
	}
	for _, tc := range spec.DLPMustRedact {
		out, changed := dlp.Scrub(tc.Input)
		if !changed || strings.Contains(out, tc.ForbiddenInOutput) {
			t.Errorf("DLP MUST redact %q from %q, got %q", tc.ForbiddenInOutput, tc.Input, out)
		}
	}

	for _, tc := range spec.DecimalExactAdd {
		got, err := decimal.Add(tc.A, tc.B)
		if err != nil {
			t.Errorf("decimal.Add(%s, %s) error: %v", tc.A, tc.B, err)
			continue
		}
		if !decimal.Equal(got, tc.Want) {
			t.Errorf("decimal.Add(%s, %s) = %s, want %s", tc.A, tc.B, got, tc.Want)
		}
	}
}
