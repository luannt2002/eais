package nl2sql

import (
	"strings"
	"unicode"
)

func hasUpperASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 'A' && s[i] <= 'Z' {
			return true
		}
	}
	return false
}

func isIdentChar(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_'
}

func quoteMixedCaseIdentifiers(sql string, snap SchemaSnapshot) string {
	mixed := make(map[string]string)
	for _, tbl := range snap.Tables {
		if hasUpperASCII(tbl.Name) {
			mixed[strings.ToLower(tbl.Name)] = tbl.Name
		}
		for _, col := range tbl.Columns {
			if hasUpperASCII(col.Name) {
				mixed[strings.ToLower(col.Name)] = col.Name
			}
		}
	}
	if len(mixed) == 0 || sql == "" {
		return sql
	}
	var out strings.Builder
	out.Grow(len(sql) + 32)
	n := len(sql)
	for i := 0; i < n; {
		ch := sql[i]
		if ch == '\'' || ch == '"' {
			quote := ch
			out.WriteByte(ch)
			i++
			for i < n {
				out.WriteByte(sql[i])
				if sql[i] == quote {
					if i+1 < n && sql[i+1] == quote {
						i++
						out.WriteByte(sql[i])
					} else {
						i++
						break
					}
				}
				i++
			}
			continue
		}
		if isIdentChar(ch) && !unicode.IsDigit(rune(ch)) {
			start := i
			for i < n && isIdentChar(sql[i]) {
				i++
			}
			tok := sql[start:i]
			if canonical, ok := mixed[strings.ToLower(tok)]; ok && hasUpperASCII(tok) {
				out.WriteByte('"')
				out.WriteString(canonical)
				out.WriteByte('"')
			} else {
				out.WriteString(tok)
			}
			continue
		}
		out.WriteByte(ch)
		i++
	}
	return out.String()
}
