package approvals

import (
	"context"
	"strings"

	"github.com/luannt2002/eais/core/contracts"
)

type ActionResult struct {
	Output    any
	AuditID   string
	AuditKind string
	AuditMeta map[string]any
}

type ActionExecutor func(ctx context.Context, pr contracts.Principal, rec Record, suffix string) (ActionResult, error)

type prefixEntry struct {
	prefix string
	exec   ActionExecutor
}

type ActionRegistry struct {
	entries []prefixEntry
}

func NewActionRegistry() *ActionRegistry {
	return &ActionRegistry{}
}

func (r *ActionRegistry) RegisterPrefix(prefix string, exec ActionExecutor) {
	if prefix == "" || exec == nil {
		return
	}
	r.entries = append(r.entries, prefixEntry{prefix: prefix, exec: exec})
}

func (r *ActionRegistry) Execute(ctx context.Context, pr contracts.Principal, rec Record) (ActionResult, bool, error) {
	if r == nil {
		return ActionResult{}, false, nil
	}
	for _, e := range r.entries {
		if strings.HasPrefix(rec.Action, e.prefix) {
			suffix := strings.TrimPrefix(rec.Action, e.prefix)
			res, err := e.exec(ctx, pr, rec, suffix)
			return res, true, err
		}
	}
	return ActionResult{}, false, nil
}
