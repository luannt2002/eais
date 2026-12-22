package dataguard

import (
	"fmt"
	"strings"
)

func FormatLogicalSchemaOverview(schema LogicalSchema) string {
	var b strings.Builder
	b.WriteString("engine=")
	b.WriteString(string(schema.Engine))
	b.WriteByte('\n')
	for _, tbl := range schema.Tables {
		safeCount := 0
		for _, f := range tbl.Fields {
			if !f.Sensitive {
				safeCount++
			}
		}
		writeLogicalTableHeader(&b, tbl)
		fmt.Fprintf(&b, " fields=%d\n", safeCount)
	}
	writeLogicalRelations(&b, schema.Relations)
	return b.String()
}

func FormatLogicalSchemaPrompt(schema LogicalSchema) string {
	var b strings.Builder
	b.WriteString("engine=")
	b.WriteString(string(schema.Engine))
	b.WriteByte('\n')
	for _, tbl := range schema.Tables {
		writeLogicalTableHeader(&b, tbl)
		b.WriteString(" fields=[")
		first := true
		for _, f := range tbl.Fields {
			if f.Sensitive {
				continue
			}
			if !first {
				b.WriteString(", ")
			}
			first = false
			b.WriteString(f.Name)
			b.WriteByte(':')
			b.WriteString(f.DataType)
			if f.PhysicalPath != "" && f.PhysicalPath != f.Name {
				b.WriteString("=>")
				b.WriteString(f.PhysicalPath)
			}
			if len(f.Picklist) > 0 {
				b.WriteString("{")
				for pi, opt := range f.Picklist {
					if pi > 0 {
						b.WriteByte('|')
					}
					b.WriteString(opt.Value)
					if opt.Label != "" && opt.Label != opt.Value {
						b.WriteByte('=')
						b.WriteString(opt.Label)
					}
				}
				b.WriteByte('}')
			}
		}
		b.WriteString("]\n")
	}
	writeLogicalRelations(&b, schema.Relations)
	return b.String()
}

func writeLogicalTableHeader(b *strings.Builder, tbl LogicalTable) {
	b.WriteString("module=")
	b.WriteString(tbl.Name)
	if tbl.PhysicalTable != "" && tbl.PhysicalTable != tbl.Name {
		b.WriteString(" physical=")
		b.WriteString(tbl.PhysicalTable)
	}
	if tbl.DiscriminatorColumn != "" && tbl.DiscriminatorValue != "" {
		b.WriteString(" filter=")
		b.WriteString(tbl.DiscriminatorColumn)
		b.WriteString("='")
		b.WriteString(tbl.DiscriminatorValue)
		b.WriteByte('\'')
	}
}

func writeLogicalRelations(b *strings.Builder, rels []LogicalRelation) {
	if len(rels) == 0 {
		return
	}
	b.WriteString("relations=[")
	for i, r := range rels {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(r.FromTable)
		b.WriteByte('.')
		b.WriteString(r.FromField)
		b.WriteString("->")
		b.WriteString(r.ToTable)
		b.WriteByte('.')
		b.WriteString(r.ToField)
	}
	b.WriteString("]\n")
}
