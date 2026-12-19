package intent

import (
	"fmt"
	"slices"
	"strings"

	"github.com/luannt2002/eais/core/contracts"
)

func Compile(defs []Def, termKnown, metricKnown func(string) bool) (*Set, error) {
	var errs []string
	fail := func(f string, a ...any) { errs = append(errs, fmt.Sprintf(f, a...)) }
	seen := make(map[string]struct{}, len(defs))
	for _, d := range defs {
		validateDef(d, seen, termKnown, metricKnown, fail)
	}
	if len(errs) > 0 {
		return nil, fmt.Errorf("intents không hợp lệ:\n  - %s", strings.Join(errs, "\n  - "))
	}
	s := &Set{
		defs:   defs,
		byName: make(map[string]Def, len(defs)),
		names:  make([]string, 0, len(defs)),
	}
	for _, d := range defs {
		s.byName[d.Name] = d
		s.names = append(s.names, d.Name)
		if contracts.RouteKind(d.Route) == contracts.RouteSQLQuery && !d.Weak {
			s.metricKeywords = append(s.metricKeywords, d.Keywords...)
		}
		if d.Weak {
			s.weakKeywords = append(s.weakKeywords, d.Keywords...)
		}
		if len(d.Terms) > 0 && !d.Weak && contracts.RouteKind(d.Route) != contracts.RouteRAG {
			s.meaningOpts = append(s.meaningOpts, d.Name)
		}
	}
	return s, nil
}

func validateDef(d Def, seen map[string]struct{}, termKnown, metricKnown func(string) bool, fail func(string, ...any)) {
	if d.Name == "" {
		fail("ý định thiếu name")
		return
	}
	if _, dup := seen[d.Name]; dup {
		fail("ý định %s khai báo hai lần", d.Name)
	}
	seen[d.Name] = struct{}{}
	route := contracts.RouteKind(d.Route)
	if !route.Valid() {
		fail("ý định %s: route %q không thuộc 12 route", d.Name, d.Route)
	} else if !Installed(route) {
		fail("ý định %s: route %s chưa cài trong luồng hỏi (đã cài: %s)", d.Name, d.Route, installedList())
	}
	if d.Capability == "" && !responseOnly(route) {
		fail("ý định %s: route %s chạm dữ liệu/model nhưng không khai capability", d.Name, d.Route)
	}
	if len(d.Keywords) == 0 {
		fail("ý định %s không có keywords nào — luật không thể khớp", d.Name)
	}
	validateDefRefs(d, termKnown, metricKnown, fail)
}

func validateDefRefs(d Def, termKnown, metricKnown func(string) bool, fail func(string, ...any)) {
	for _, t := range d.Terms {
		if !termKnown(t) {
			fail("ý định %s: term %q chưa khai báo trong lexicon", d.Name, t)
		}
	}
	for t, m := range d.MetricByTerm {
		if !termKnown(t) {
			fail("ý định %s: metric_by_term dùng term %q chưa khai báo", d.Name, t)
		}
		if !metricKnown(m) {
			fail("ý định %s: chỉ số %q chưa khai báo trong metrics", d.Name, m)
		}
	}
	if d.Derived != "" && !metricKnown(d.Derived) {
		fail("ý định %s: chỉ số dẫn xuất %q chưa khai báo", d.Name, d.Derived)
	}
	for _, sl := range d.Slots {
		if sl.From != "entity" && sl.From != "period" {
			fail("ý định %s: khe %s có from %q (chỉ nhận entity|period)", d.Name, sl.Name, sl.From)
		}
		if sl.Default != "" && sl.Default != "today" && sl.Default != "this_month" {
			fail("ý định %s: khe %s default %q (chỉ nhận today|this_month)", d.Name, sl.Name, sl.Default)
		}
	}
}

func topPriority(defs []Def) []string {
	best := 0
	for i, d := range defs {
		if i == 0 || d.Priority > best {
			best = d.Priority
		}
	}
	var out []string
	for _, d := range defs {
		if d.Priority == best {
			out = append(out, d.Name)
		}
	}
	return out
}

func Installed(r contracts.RouteKind) bool { return r.Implemented() }

func installedList() string {
	routes := contracts.ImplementedRoutes()
	names := make([]string, len(routes))
	for i, r := range routes {
		names[i] = string(r)
	}
	return strings.Join(names, ", ")
}

func responseOnly(r contracts.RouteKind) bool {
	return r == contracts.RouteClarification || r == contracts.RouteReject
}

func (s *Set) MetricKeywords() []string {
	if s == nil {
		return nil
	}
	return slices.Clone(s.metricKeywords)
}

func (s *Set) WeakKeywords() []string {
	if s == nil {
		return nil
	}
	return slices.Clone(s.weakKeywords)
}

func (s *Set) Names() []string {
	if s == nil {
		return nil
	}
	return slices.Clone(s.names)
}

func (s *Set) Def(name string) (Def, bool) {
	if s == nil {
		return Def{}, false
	}
	d, ok := s.byName[name]
	return d, ok
}
