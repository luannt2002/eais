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

var forbiddenWriteSQLTokens = map[string]struct{}{
	"drop":      {},
	"truncate":  {},
	"alter":     {},
	"grant":     {},
	"revoke":    {},
	"copy":      {},
	"outfile":   {},
	"dumpfile":  {},
	"load_file": {},
	"pg_sleep":  {},
	"execute":   {},
	"call":      {},
}

var forbiddenWriteMongoOps = map[string]struct{}{
	"$where":       {},
	"$function":    {},
	"$accumulator": {},
	"$out":         {},
	"$merge":       {},
}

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
	if strings.Contains(raw, "--") || strings.Contains(raw, "/*") || strings.Contains(raw, "*/") || strings.Contains(raw, "#") {
		return fmt.Errorf("%w: SQL comments are forbidden in write plans", ErrUnsafeWriteQuery)
	}
	norm := collapseASCIIWhitespace(raw)
	low := strings.ToLower(norm)
	if bad := findForbiddenSQLToken(low); bad != "" {
		return fmt.Errorf("%w: forbidden keyword %q", ErrUnsafeWriteQuery, bad)
	}
	target := strings.ToLower(strings.TrimSpace(plan.Target))
	switch plan.Op {
	case WriteCreate:
		if !strings.HasPrefix(low, "insert into ") {
			return fmt.Errorf("%w: create must start with INSERT INTO", ErrUnsafeWriteQuery)
		}
		if !sqlTargetMatches(low[len("insert into "):], target) {
			return fmt.Errorf("%w: INSERT target does not match %q", ErrUnsafeWriteQuery, plan.Target)
		}
	case WriteUpdate:
		if !strings.HasPrefix(low, "update ") {
			return fmt.Errorf("%w: update must start with UPDATE", ErrUnsafeWriteQuery)
		}
		if !sqlTargetMatches(low[len("update "):], target) {
			return fmt.Errorf("%w: UPDATE target does not match %q", ErrUnsafeWriteQuery, plan.Target)
		}
		if !hasNonTrivialWhere(low) {
			return ErrUnscopedMutation
		}
	case WriteDelete:
		if !strings.HasPrefix(low, "delete from ") {
			return fmt.Errorf("%w: delete must start with DELETE FROM", ErrUnsafeWriteQuery)
		}
		if !sqlTargetMatches(low[len("delete from "):], target) {
			return fmt.Errorf("%w: DELETE target does not match %q", ErrUnsafeWriteQuery, plan.Target)
		}
		if !hasNonTrivialWhere(low) {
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

func collapseASCIIWhitespace(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func findForbiddenSQLToken(low string) string {
	var word strings.Builder
	check := func() string {
		if word.Len() == 0 {
			return ""
		}
		tok := word.String()
		word.Reset()
		if _, bad := forbiddenWriteSQLTokens[tok]; bad {
			return tok
		}
		return ""
	}
	inQuote := byte(0)
	for i := 0; i < len(low); i++ {
		c := low[i]
		if inQuote != 0 {
			if c == inQuote {
				inQuote = 0
			}
			continue
		}
		if c == '\'' || c == '"' || c == '`' {
			if bad := check(); bad != "" {
				return bad
			}
			inQuote = c
			continue
		}
		if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '_' {
			word.WriteByte(c)
			continue
		}
		if bad := check(); bad != "" {
			return bad
		}
	}
	return check()
}

func sqlTargetMatches(rest, target string) bool {
	rest = strings.TrimSpace(rest)
	i := 0
	for i < len(rest) && rest[i] != ' ' && rest[i] != '(' {
		i++
	}
	ident := strings.Trim(rest[:i], "\"`")
	if dot := strings.LastIndexByte(ident, '.'); dot >= 0 {
		ident = strings.Trim(ident[dot+1:], "\"`")
	}
	return ident == target
}

func hasNonTrivialWhere(low string) bool {
	idx := strings.Index(low, " where ")
	if idx < 0 {
		return false
	}
	clause := strings.TrimSpace(low[idx+len(" where "):])
	if clause == "" {
		return false
	}
	compact := strings.ReplaceAll(clause, " ", "")
	if compact == "1=1" || compact == "true" || strings.Contains(compact, "or1=1") || strings.Contains(compact, "ortrue") {
		return false
	}
	return true
}

func validateMongoWrite(plan WritePlan) error {
	var payload map[string]any
	if err := json.Unmarshal([]byte(plan.RawQuery), &payload); err != nil {
		return fmt.Errorf("%w: MongoDB write must be a JSON object", ErrUnsafeWriteQuery)
	}
	if err := scanForbiddenMongoWriteOps(payload); err != nil {
		return err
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

func scanForbiddenMongoWriteOps(v any) error {
	switch node := v.(type) {
	case map[string]any:
		for k, val := range node {
			if _, bad := forbiddenWriteMongoOps[k]; bad {
				return fmt.Errorf("%w: forbidden MongoDB operator %q", ErrUnsafeWriteQuery, k)
			}
			if err := scanForbiddenMongoWriteOps(val); err != nil {
				return err
			}
		}
	case []any:
		for _, elem := range node {
			if err := scanForbiddenMongoWriteOps(elem); err != nil {
				return err
			}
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
