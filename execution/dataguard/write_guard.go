package dataguard

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

type WriteOp string

const (
	WriteCreate WriteOp = "create"
	WriteUpdate WriteOp = "update"
	WriteDelete WriteOp = "delete"
)

var (
	ErrWriteForbidden   = errors.New("dataguard: write operation not permitted by CRUD rights")
	ErrUnsafeWriteQuery = errors.New("dataguard: write query failed safety validation")
	ErrUnscopedMutation = errors.New("dataguard: update or delete must include an explicit filter")
	ErrInvalidWriteOp   = errors.New("dataguard: invalid write operation")
)

type WritePlan struct {
	Engine   EngineKind
	Op       WriteOp
	Target   string
	RawQuery string
	Params   []any
}

type WriteDecision struct {
	Allowed             bool
	RequiresFourEyes    bool
	NormalizedOperation WriteOp
	Reason              string
}

func ValidateWritePlan(plan WritePlan, allowedCRUD []string, requireApprovalFor []string) (WriteDecision, error) {
	if !plan.Engine.Valid() {
		return WriteDecision{}, fmt.Errorf("%w: %q", ErrInvalidEngine, plan.Engine)
	}
	if plan.Op != WriteCreate && plan.Op != WriteUpdate && plan.Op != WriteDelete {
		return WriteDecision{}, fmt.Errorf("%w: %q", ErrInvalidWriteOp, plan.Op)
	}
	if !stringInSlice(allowedCRUD, string(plan.Op)) {
		return WriteDecision{Allowed: false, Reason: ErrWriteForbidden.Error()}, ErrWriteForbidden
	}
	if strings.TrimSpace(plan.Target) == "" || !isSafeIdent(strings.TrimSpace(plan.Target)) {
		return WriteDecision{Allowed: false, Reason: "invalid target table or collection"}, ErrUnsafeWriteQuery
	}

	var err error
	switch plan.Engine {
	case EnginePostgres, EngineMySQL:
		err = validateSQLWrite(plan)
	case EngineMongoDB:
		err = validateMongoWrite(plan)
	}
	if err != nil {
		return WriteDecision{Allowed: false, Reason: err.Error()}, err
	}

	needsApproval := len(requireApprovalFor) == 0 || stringInSlice(requireApprovalFor, string(plan.Op))
	return WriteDecision{
		Allowed:             true,
		RequiresFourEyes:    needsApproval,
		NormalizedOperation: plan.Op,
	}, nil
}

func validateSQLWrite(plan WritePlan) error {
	raw := strings.TrimSpace(plan.RawQuery)
	if raw == "" || strings.Contains(raw, ";") {
		return fmt.Errorf("%w: empty or multi-statement SQL", ErrUnsafeWriteQuery)
	}
	low := strings.ToLower(raw)
	for _, ddl := range []string{"drop ", "truncate ", "alter ", "grant ", "revoke "} {
		if strings.Contains(low, ddl) {
			return fmt.Errorf("%w: DDL keyword forbidden", ErrUnsafeWriteQuery)
		}
	}
	switch plan.Op {
	case WriteCreate:
		if !strings.HasPrefix(low, "insert into ") {
			return fmt.Errorf("%w: create must start with INSERT INTO", ErrUnsafeWriteQuery)
		}
	case WriteUpdate:
		if !strings.HasPrefix(low, "update ") {
			return fmt.Errorf("%w: update must start with UPDATE", ErrUnsafeWriteQuery)
		}
		if !strings.Contains(low, " where ") {
			return ErrUnscopedMutation
		}
	case WriteDelete:
		if !strings.HasPrefix(low, "delete from ") {
			return fmt.Errorf("%w: delete must start with DELETE FROM", ErrUnsafeWriteQuery)
		}
		if !strings.Contains(low, " where ") {
			return ErrUnscopedMutation
		}
	}
	if plan.Engine == EnginePostgres && !strings.Contains(raw, "$1") {
		return fmt.Errorf("%w: PostgreSQL write must use $1 positional parameters", ErrUnsafeWriteQuery)
	}
	if plan.Engine == EngineMySQL && !strings.Contains(raw, "?") {
		return fmt.Errorf("%w: MySQL write must use ? positional parameters", ErrUnsafeWriteQuery)
	}
	return nil
}

func validateMongoWrite(plan WritePlan) error {
	var payload map[string]any
	if err := json.Unmarshal([]byte(plan.RawQuery), &payload); err != nil {
		return fmt.Errorf("%w: MongoDB write must be a JSON object", ErrUnsafeWriteQuery)
	}
	if plan.Op == WriteCreate {
		doc, ok := payload["document"].(map[string]any)
		if !ok || len(doc) == 0 {
			return fmt.Errorf("%w: MongoDB create requires non-empty 'document'", ErrUnsafeWriteQuery)
		}
		return nil
	}
	filter, ok := payload["filter"].(map[string]any)
	if !ok || len(filter) == 0 {
		return ErrUnscopedMutation
	}
	if plan.Op == WriteUpdate {
		upd, ok := payload["update"].(map[string]any)
		if !ok || len(upd) == 0 {
			return fmt.Errorf("%w: MongoDB update requires non-empty 'update'", ErrUnsafeWriteQuery)
		}
	}
	return nil
}

func stringInSlice(list []string, target string) bool {
	for _, s := range list {
		if strings.EqualFold(strings.TrimSpace(s), target) {
			return true
		}
	}
	return false
}
