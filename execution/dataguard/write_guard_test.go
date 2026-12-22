package dataguard

import (
	"errors"
	"testing"
)

func TestValidateWritePlanSQLAdversarialCases(t *testing.T) {
	crud := []string{"create", "update", "delete"}
	cases := []struct {
		name    string
		plan    WritePlan
		wantErr error
	}{
		{
			name: "valid postgres update with multiline and param",
			plan: WritePlan{
				Engine:   EnginePostgres,
				Op:       WriteUpdate,
				Target:   "orders",
				RawQuery: "UPDATE orders\nSET status = $1\nWHERE id = $2",
			},
		},
		{
			name: "valid mysql insert with quoted target",
			plan: WritePlan{
				Engine:   EngineMySQL,
				Op:       WriteCreate,
				Target:   "orders",
				RawQuery: "INSERT INTO `orders` (code, amount) VALUES (?, ?)",
			},
		},
		{
			name: "valid postgres delete with schema-qualified target",
			plan: WritePlan{
				Engine:   EnginePostgres,
				Op:       WriteDelete,
				Target:   "orders",
				RawQuery: `DELETE FROM public."orders" WHERE id = $1`,
			},
		},
		{
			name: "blocks comment obfuscation fake where",
			plan: WritePlan{
				Engine:   EnginePostgres,
				Op:       WriteUpdate,
				Target:   "orders",
				RawQuery: "UPDATE orders SET status = $1 /* where id = 1 */",
			},
			wantErr: ErrUnsafeWriteQuery,
		},
		{
			name: "blocks line comment fake where",
			plan: WritePlan{
				Engine:   EnginePostgres,
				Op:       WriteDelete,
				Target:   "orders",
				RawQuery: "DELETE FROM orders -- where id = $1",
			},
			wantErr: ErrUnsafeWriteQuery,
		},
		{
			name: "blocks target mismatch hijacking users table",
			plan: WritePlan{
				Engine:   EnginePostgres,
				Op:       WriteDelete,
				Target:   "orders",
				RawQuery: "DELETE FROM users WHERE id = $1",
			},
			wantErr: ErrUnsafeWriteQuery,
		},
		{
			name: "blocks tautology where 1=1",
			plan: WritePlan{
				Engine:   EnginePostgres,
				Op:       WriteDelete,
				Target:   "orders",
				RawQuery: "DELETE FROM orders WHERE id = $1 OR 1 = 1",
			},
			wantErr: ErrUnscopedMutation,
		},
		{
			name: "blocks multi-statement semicolon",
			plan: WritePlan{
				Engine:   EnginePostgres,
				Op:       WriteUpdate,
				Target:   "orders",
				RawQuery: "UPDATE orders SET status = $1 WHERE id = $2; DROP TABLE users",
			},
			wantErr: ErrUnsafeWriteQuery,
		},
		{
			name: "blocks tab-separated DDL keyword",
			plan: WritePlan{
				Engine:   EnginePostgres,
				Op:       WriteCreate,
				Target:   "orders",
				RawQuery: "INSERT INTO orders (x) VALUES ($1) /* */ DROP\tTABLE orders",
			},
			wantErr: ErrUnsafeWriteQuery,
		},
		{
			name: "blocks unparameterized postgres write",
			plan: WritePlan{
				Engine:   EnginePostgres,
				Op:       WriteUpdate,
				Target:   "orders",
				RawQuery: "UPDATE orders SET status = 'paid' WHERE id = 1",
			},
			wantErr: ErrUnsafeWriteQuery,
		},
		{
			name: "blocks unparameterized mysql write",
			plan: WritePlan{
				Engine:   EngineMySQL,
				Op:       WriteUpdate,
				Target:   "orders",
				RawQuery: "UPDATE orders SET status = 'paid' WHERE id = 1",
			},
			wantErr: ErrUnsafeWriteQuery,
		},
		{
			name: "blocks pg_sleep injection",
			plan: WritePlan{
				Engine:   EnginePostgres,
				Op:       WriteUpdate,
				Target:   "orders",
				RawQuery: "UPDATE orders SET status = $1 WHERE pg_sleep(5) IS NULL",
			},
			wantErr: ErrUnsafeWriteQuery,
		},
		{
			name: "blocks invalid target identifier",
			plan: WritePlan{
				Engine:   EnginePostgres,
				Op:       WriteDelete,
				Target:   "orders; DROP TABLE x",
				RawQuery: "DELETE FROM orders WHERE id = $1",
			},
			wantErr: ErrUnsafeWriteQuery,
		},
		{
			name: "blocks invalid engine",
			plan: WritePlan{
				Engine:   EngineKind("sqlite"),
				Op:       WriteCreate,
				Target:   "orders",
				RawQuery: "INSERT INTO orders VALUES ($1)",
			},
			wantErr: ErrInvalidEngine,
		},
		{
			name: "blocks invalid write op",
			plan: WritePlan{
				Engine:   EnginePostgres,
				Op:       WriteOp("drop"),
				Target:   "orders",
				RawQuery: "DROP TABLE orders",
			},
			wantErr: ErrInvalidWriteOp,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dec, err := ValidateWritePlan(tc.plan, crud, []string{"delete"})
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("got err=%v, want %v (dec=%+v)", err, tc.wantErr, dec)
				}
				if dec.Allowed {
					t.Fatalf("expected Allowed=false on error")
				}
				return
			}
			if err != nil || !dec.Allowed {
				t.Fatalf("expected allowed, got dec=%+v err=%v", dec, err)
			}
		})
	}
}

func TestValidateWritePlanMongoDBAndCRUDRights(t *testing.T) {
	if _, err := ValidateWritePlan(WritePlan{
		Engine:   EngineMongoDB,
		Op:       WriteDelete,
		Target:   "orders",
		RawQuery: `{"filter":{"_id":"1"}}`,
	}, []string{"create"}, nil); !errors.Is(err, ErrWriteForbidden) {
		t.Fatalf("expected ErrWriteForbidden, got %v", err)
	}

	mongoRejects := []struct {
		name    string
		op      WriteOp
		query   string
		wantErr error
	}{
		{"invalid json", WriteCreate, `{not-json`, ErrUnsafeWriteQuery},
		{"empty document on create", WriteCreate, `{"document":{}}`, ErrUnsafeWriteQuery},
		{"empty filter on update", WriteUpdate, `{"filter":{},"update":{"$set":{"a":1}}}`, ErrUnscopedMutation},
		{"empty update body", WriteUpdate, `{"filter":{"_id":"1"},"update":{}}`, ErrUnsafeWriteQuery},
		{"nested $where in filter", WriteUpdate, `{"filter":{"$and":[{"$where":"this.x==1"}]},"update":{"$set":{"a":1}}}`, ErrUnsafeWriteQuery},
		{"$function in update", WriteUpdate, `{"filter":{"_id":"1"},"update":{"$set":{"x":{"$function":{"body":"return 1"}}}}}`, ErrUnsafeWriteQuery},
		{"$out in create document", WriteCreate, `{"document":{"$out":"stolen"}}`, ErrUnsafeWriteQuery},
	}
	for _, tc := range mongoRejects {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ValidateWritePlan(WritePlan{
				Engine:   EngineMongoDB,
				Op:       tc.op,
				Target:   "orders",
				RawQuery: tc.query,
			}, []string{"create", "update", "delete"}, nil)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("got err=%v, want %v", err, tc.wantErr)
			}
		})
	}

	dec, err := ValidateWritePlan(WritePlan{
		Engine:   EngineMongoDB,
		Op:       WriteUpdate,
		Target:   "orders",
		RawQuery: `{"filter":{"_id":"ord-1"},"update":{"$set":{"status":"approved"}}}`,
	}, []string{"update"}, nil)
	if err != nil || !dec.Allowed || !dec.RequiresFourEyes {
		t.Fatalf("expected allowed with default four-eyes, got dec=%+v err=%v", dec, err)
	}
}
