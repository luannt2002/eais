package nl2sql

import (
	"fmt"
	"slices"
	"strings"
)

const (
	DefaultMaxSchemaPromptChars = 14000
	DefaultMaxEnumSamples       = 5
	DefaultMaxFKHops            = 2
	DefaultMaxSchemaTables      = 8
)

var noiseHubTables = map[string]struct{}{
	"audit_logs":        {},
	"activity_logs":     {},
	"sessions":          {},
	"user_sessions":     {},
	"migrations":        {},
	"schema_migrations": {},
	"jobs":              {},
	"background_jobs":   {},
	"event_logs":        {},
	"system_logs":       {},
	"logs":              {},
}

func IsNoiseHubTable(tableName string) bool {
	_, ok := noiseHubTables[strings.ToLower(strings.TrimSpace(tableName))]
	return ok
}

func BuildSchemaOverview(snap SchemaSnapshot) string {
	var sb strings.Builder
	if snap.CatalogName != "" {
		fmt.Fprintf(&sb, "DB_OVERVIEW (%s, %d tables):\n", snap.CatalogName, len(snap.Tables))
	} else {
		fmt.Fprintf(&sb, "DB_OVERVIEW (%d tables):\n", len(snap.Tables))
	}
	fkByTable := make(map[string][]string, len(snap.Tables))
	for _, r := range snap.Relationships {
		from := strings.ToLower(strings.TrimSpace(r.FromTable))
		to := strings.TrimSpace(r.ToTable)
		if from != "" && to != "" && !slices.Contains(fkByTable[from], to) {
			fkByTable[from] = append(fkByTable[from], to)
		}
	}
	for _, tbl := range snap.Tables {
		fmt.Fprintf(&sb, "- %s", tbl.Name)
		if desc := strings.TrimSpace(tbl.Description); desc != "" {
			fmt.Fprintf(&sb, ": %s", desc)
		}
		fks := fkByTable[strings.ToLower(strings.TrimSpace(tbl.Name))]
		slices.Sort(fks)
		if len(fks) > 0 {
			fmt.Fprintf(&sb, " (cols:%d; fk->%s)", len(tbl.Columns), strings.Join(fks, ","))
		} else {
			fmt.Fprintf(&sb, " (cols:%d)", len(tbl.Columns))
		}
		sb.WriteByte('\n')
	}
	return sb.String()
}

func ExpandFKBridges(snap SchemaSnapshot, seeds []string, maxHops, maxTables int) []string {
	if maxHops <= 0 {
		maxHops = DefaultMaxFKHops
	}
	if maxTables <= 0 {
		maxTables = DefaultMaxSchemaTables
	}
	adj := make(map[string][]string, len(snap.Tables))
	for _, r := range snap.Relationships {
		f := strings.ToLower(strings.TrimSpace(r.FromTable))
		t := strings.ToLower(strings.TrimSpace(r.ToTable))
		if f == "" || t == "" || f == t {
			continue
		}
		if !slices.Contains(adj[f], t) {
			adj[f] = append(adj[f], t)
		}
		if !slices.Contains(adj[t], f) {
			adj[t] = append(adj[t], f)
		}
	}
	for k := range adj {
		slices.Sort(adj[k])
	}

	seedSet := make(map[string]struct{}, len(seeds))
	ordered := make([]string, 0, maxTables)
	addTable := func(name string) bool {
		k := strings.ToLower(strings.TrimSpace(name))
		if k == "" {
			return false
		}
		if _, ok := seedSet[k]; ok {
			return true
		}
		if len(ordered) >= maxTables {
			return false
		}
		seedSet[k] = struct{}{}
		ordered = append(ordered, k)
		return true
	}

	cleanSeeds := make([]string, 0, len(seeds))
	for _, s := range seeds {
		k := strings.ToLower(strings.TrimSpace(s))
		if k != "" && addTable(k) {
			cleanSeeds = append(cleanSeeds, k)
		}
	}

	for i := 0; i < len(cleanSeeds) && len(ordered) < maxTables; i++ {
		for j := i + 1; j < len(cleanSeeds) && len(ordered) < maxTables; j++ {
			path := shortestFKBridge(adj, cleanSeeds[i], cleanSeeds[j], maxHops, seedSet)
			for _, hop := range path {
				if !addTable(hop) {
					break
				}
			}
		}
	}

	if len(cleanSeeds) <= 2 && len(ordered) < maxTables {
		for _, s := range cleanSeeds {
			for _, nb := range adj[s] {
				if IsNoiseHubTable(nb) {
					continue
				}
				if !addTable(nb) {
					break
				}
			}
		}
	}
	slices.Sort(ordered)
	return ordered
}

func shortestFKBridge(adj map[string][]string, start, goal string, maxHops int, allowedSeeds map[string]struct{}) []string {
	type node struct {
		name  string
		depth int
	}
	prev := map[string]string{}
	vis := map[string]struct{}{start: {}}
	queue := []node{{name: start, depth: 0}}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if cur.name == goal {
			var path []string
			for p := prev[goal]; p != "" && p != start; p = prev[p] {
				path = append(path, p)
			}
			slices.Reverse(path)
			return path
		}
		if cur.depth >= maxHops {
			continue
		}
		for _, nb := range adj[cur.name] {
			if _, seen := vis[nb]; seen {
				continue
			}
			if nb != goal && IsNoiseHubTable(nb) {
				if _, isSeed := allowedSeeds[nb]; !isSeed {
					continue
				}
			}
			vis[nb] = struct{}{}
			prev[nb] = cur.name
			queue = append(queue, node{name: nb, depth: cur.depth + 1})
		}
	}
	return nil
}

func FormatSchemaPromptWithBudget(snap SchemaSnapshot, maxChars int) string {
	if maxChars <= 0 {
		maxChars = DefaultMaxSchemaPromptChars
	}
	full := FormatSchemaPrompt(snap)
	if len(full) <= maxChars {
		return full
	}
	trimmed := snap
	trimmed.VerifiedExamples = nil
	if s := FormatSchemaPrompt(trimmed); len(s) <= maxChars {
		return s
	}
	if len(trimmed.BusinessRules) > 5 {
		trimmed.BusinessRules = trimmed.BusinessRules[:5]
		if s := FormatSchemaPrompt(trimmed); len(s) <= maxChars {
			return s
		}
	}
	s := FormatSchemaPrompt(trimmed)
	if len(s) <= maxChars {
		return s
	}
	const marker = "\n...[SCHEMA_TRUNCATED_TO_BUDGET]"
	if maxChars <= len(marker) {
		return s[:maxChars]
	}
	return s[:maxChars-len(marker)] + marker
}
