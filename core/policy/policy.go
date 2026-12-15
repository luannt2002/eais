package policy

import (
	"fmt"
	"slices"
	"strings"

	"github.com/luannt2002/eais/core/contracts"
)

type ScopeKind string

const (
	CapMetricsRead               = "metrics.read"
	CapConfigDraftTest           = "config.draft.test"
	ScopeAll           ScopeKind = "all"
	ScopeAttribute     ScopeKind = "attribute"
)

func (s ScopeKind) Valid() bool {
	return s == ScopeAll || s == ScopeAttribute
}

type RoleDef struct {
	Capabilities []string  `yaml:"capabilities"`
	Scope        ScopeKind `yaml:"scope"`
}

type Config struct {
	Roles map[string]RoleDef `yaml:"roles"`
}

type Policy struct {
	roles    map[string]RoleDef
	capIndex map[string]map[string]struct{}
	allRoles map[string]struct{}
}

func New(roles map[string]RoleDef) Policy {
	cp := make(map[string]RoleDef, len(roles))
	for k, v := range roles {
		cp[k] = RoleDef{Capabilities: slices.Clone(v.Capabilities), Scope: v.Scope}
	}
	p := Policy{roles: cp}
	p.Compile()
	return p
}

func (p *Policy) Compile() {
	if p == nil {
		return
	}
	p.capIndex = make(map[string]map[string]struct{}, len(p.roles))
	p.allRoles = make(map[string]struct{}, len(p.roles))
	for name, rd := range p.roles {
		if rd.Scope == ScopeAll {
			p.allRoles[name] = struct{}{}
		}
		caps := make(map[string]struct{}, len(rd.Capabilities))
		for _, c := range rd.Capabilities {
			caps[c] = struct{}{}
		}
		p.capIndex[name] = caps
	}
}

func (p *Policy) SetRole(name string, def RoleDef) {
	if p == nil {
		return
	}
	if p.roles == nil {
		p.roles = make(map[string]RoleDef)
	}
	cp := RoleDef{Capabilities: slices.Clone(def.Capabilities), Scope: def.Scope}
	p.roles[name] = cp
	if p.capIndex != nil {
		caps := make(map[string]struct{}, len(cp.Capabilities))
		for _, c := range cp.Capabilities {
			caps[c] = struct{}{}
		}
		p.capIndex[name] = caps
	}
	if p.allRoles != nil {
		if cp.Scope == ScopeAll {
			p.allRoles[name] = struct{}{}
		} else {
			delete(p.allRoles, name)
		}
	}
}

func (p Policy) Role(name string) (RoleDef, bool) {
	rd, ok := p.roles[name]
	if !ok {
		return RoleDef{}, false
	}
	return RoleDef{Capabilities: slices.Clone(rd.Capabilities), Scope: rd.Scope}, true
}

func (p Policy) RoleNames() []string {
	out := make([]string, 0, len(p.roles))
	for name := range p.roles {
		out = append(out, name)
	}
	slices.Sort(out)
	return out
}

func (p Policy) CapabilitiesFor(pr contracts.Principal) []string {
	if len(pr.Roles) == 0 {
		return []string{}
	}
	seen := make(map[string]struct{})
	for _, r := range pr.Roles {
		if rd, ok := p.roles[r]; ok {
			for _, c := range rd.Capabilities {
				if p.Allows(pr, c) {
					seen[c] = struct{}{}
				}
			}
		}
	}
	out := make([]string, 0, len(seen))
	for c := range seen {
		out = append(out, c)
	}
	slices.Sort(out)
	return out
}

func (p Policy) HasScopeAll(pr contracts.Principal) bool {
	if pr.IsDelegated() {
		return false
	}
	for _, r := range pr.Roles {
		if p.roleHasAllScope(r) {
			return true
		}
	}
	return false
}

func (p Policy) Validate() error {
	var errs []string
	if len(p.roles) == 0 {
		errs = append(errs, "policy không có vai nào")
	}
	for name, r := range p.roles {
		if strings.TrimSpace(name) == "" {
			errs = append(errs, "policy có tên vai rỗng")
		}
		if !r.Scope.Valid() {
			errs = append(errs, fmt.Sprintf("vai %s: scope phải là %s hoặc %s, đang là %q", name, ScopeAll, ScopeAttribute, r.Scope))
		}
		for _, cap := range r.Capabilities {
			if strings.TrimSpace(cap) == "" {
				errs = append(errs, fmt.Sprintf("vai %s: chứa capability rỗng", name))
			}
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("policy không hợp lệ:\n  - %s", strings.Join(errs, "\n  - "))
	}
	return nil
}

func (p Policy) roleHasCapability(role, capability string) bool {
	if p.capIndex != nil {
		_, ok := p.capIndex[role][capability]
		return ok
	}
	return slices.Contains(p.roles[role].Capabilities, capability)
}

func (p Policy) roleHasAllScope(role string) bool {
	if p.allRoles != nil {
		_, ok := p.allRoles[role]
		return ok
	}
	return p.roles[role].Scope == ScopeAll
}

func (p Policy) Allows(pr contracts.Principal, capability string) bool {
	if capability == "" || !pr.DelegationAllows(capability) {
		return false
	}
	for _, role := range pr.Roles {
		if p.roleHasCapability(role, capability) {
			return true
		}
	}
	return false
}

func (p Policy) Holding(pr contracts.Principal, capability string) contracts.Principal {
	if capability == "" {
		return pr
	}
	out := pr
	out.Roles = nil
	if !pr.DelegationAllows(capability) {
		return out
	}
	for _, role := range pr.Roles {
		if p.roleHasCapability(role, capability) {
			out.Roles = append(out.Roles, role)
		}
	}
	return out
}

func (p Policy) InScope(pr contracts.Principal, lineage []string) bool {
	if len(pr.Roles) == 0 {
		return false
	}
	if !pr.IsDelegated() {
		for _, role := range pr.Roles {
			if p.roleHasAllScope(role) {
				return true
			}
		}
	}
	rest := pr.Attributes["entity_scope"]
	if rest == "" || len(lineage) == 0 {
		return false
	}
	var lineageSet map[string]struct{}
	if len(lineage) > 2 {
		lineageSet = make(map[string]struct{}, len(lineage))
		for _, k := range lineage {
			lineageSet[k] = struct{}{}
		}
	}
	for rest != "" {
		var raw string
		raw, rest, _ = strings.Cut(rest, ",")
		scopeKey := strings.TrimSpace(raw)
		if scopeKey == "" {
			continue
		}
		if lineageSet != nil {
			if _, ok := lineageSet[scopeKey]; ok {
				return true
			}
			continue
		}
		if slices.Contains(lineage, scopeKey) {
			return true
		}
	}
	return false
}
