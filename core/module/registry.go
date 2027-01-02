package module

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/luannt2002/eais/core/policy"
)

const (
	NameChatbot   = "chatbot"
	NameSheetOps  = "sheetops"
	NameReconcile = "reconcile"
	NameNL2SQL    = "nl2sql"
)

func AllKnownNames() []string {
	return []string{NameChatbot, NameSheetOps, NameReconcile, NameNL2SQL}
}

func ParseEnabledSpec(raw string, defaultAll []string) ([]string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || strings.EqualFold(trimmed, "all") {
		out := make([]string, len(defaultAll))
		copy(out, defaultAll)
		return out, nil
	}
	if strings.EqualFold(trimmed, "none") {
		return []string{}, nil
	}
	known := make(map[string]struct{}, len(defaultAll))
	for _, k := range defaultAll {
		known[strings.ToLower(k)] = struct{}{}
	}
	seen := make(map[string]struct{})
	out := make([]string, 0)
	for _, part := range strings.Split(trimmed, ",") {
		name := strings.ToLower(strings.TrimSpace(part))
		if name == "" {
			return nil, fmt.Errorf("EAIS_MODULES: empty entry in %q", raw)
		}
		if name == "none" || name == "all" {
			return nil, fmt.Errorf("EAIS_MODULES: %q cannot be combined with other module names", name)
		}
		if len(known) > 0 {
			if _, ok := known[name]; !ok {
				return nil, fmt.Errorf("EAIS_MODULES: unknown module %q (allowed: %s, all, none)", name, strings.Join(defaultAll, ", "))
			}
		}
		if _, dup := seen[name]; !dup {
			seen[name] = struct{}{}
			out = append(out, name)
		}
	}
	return out, nil
}

type Registry struct {
	modules []Module
	byName  map[string]Module
}

func NewRegistry(available []Module, enabledNames []string) (*Registry, error) {
	availMap := make(map[string]Module, len(available))
	for _, m := range available {
		if m == nil {
			continue
		}
		name := strings.ToLower(strings.TrimSpace(m.Name()))
		if name == "" {
			return nil, fmt.Errorf("module: empty module name")
		}
		if _, dup := availMap[name]; dup {
			return nil, fmt.Errorf("module: duplicate module %q", name)
		}
		availMap[name] = m
	}
	reg := &Registry{
		modules: make([]Module, 0, len(enabledNames)),
		byName:  make(map[string]Module, len(enabledNames)),
	}
	for _, rawName := range enabledNames {
		name := strings.ToLower(strings.TrimSpace(rawName))
		if name == "" {
			continue
		}
		m, ok := availMap[name]
		if !ok {
			continue
		}
		if _, exists := reg.byName[name]; exists {
			continue
		}
		reg.modules = append(reg.modules, m)
		reg.byName[name] = m
	}
	return reg, nil
}

func (r *Registry) Enabled(name string) bool {
	if r == nil {
		return false
	}
	_, ok := r.byName[strings.ToLower(strings.TrimSpace(name))]
	return ok
}

func (r *Registry) Names() []string {
	if r == nil {
		return []string{}
	}
	out := make([]string, 0, len(r.modules))
	for _, m := range r.modules {
		out = append(out, m.Name())
	}
	return out
}

func (r *Registry) Modules() []Module {
	if r == nil {
		return nil
	}
	out := make([]Module, len(r.modules))
	copy(out, r.modules)
	return out
}

func (r *Registry) RegisterAll(mux *http.ServeMux, deps CoreDeps) error {
	if r == nil {
		return nil
	}
	for _, m := range r.modules {
		policy.RegisterCapabilities(m.Capabilities()...)
		if err := m.RegisterRoutes(mux, deps); err != nil {
			return fmt.Errorf("module %s register routes: %w", m.Name(), err)
		}
	}
	return nil
}

func (r *Registry) Manifests() []Manifest {
	if r == nil {
		return []Manifest{}
	}
	out := make([]Manifest, 0, len(r.modules))
	for _, m := range r.modules {
		man := m.Manifest()
		if man.Name == "" {
			man.Name = m.Name()
		}
		if man.RequiredCaps == nil {
			man.RequiredCaps = []string{}
		}
		if man.Routes == nil {
			man.Routes = []string{}
		}
		if man.NavItems == nil {
			man.NavItems = []NavItem{}
		}
		out = append(out, man)
	}
	slices.SortFunc(out, func(a, b Manifest) int {
		return strings.Compare(a.Name, b.Name)
	})
	return out
}

func (r *Registry) HealthCheckAll(ctx context.Context) map[string]error {
	out := make(map[string]error)
	if r == nil {
		return out
	}
	for _, m := range r.modules {
		if err := m.HealthCheck(ctx); err != nil {
			out[m.Name()] = err
		}
	}
	return out
}
