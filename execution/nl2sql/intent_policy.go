package nl2sql

import (
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/luannt2002/eais/pkg/sqlguard"
	"golang.org/x/text/unicode/norm"
)

type SessionOverrides struct {
	TimeCleared        bool `json:"time_cleared,omitempty"`
	BreakdownCleared   bool `json:"breakdown_cleared,omitempty"`
	EntityAllScope     bool `json:"entity_all_scope,omitempty"`
	NoClarification    bool `json:"no_clarification,omitempty"`
	ClarificationAsked bool `json:"clarification_asked,omitempty"`
}

type TurnIntent struct {
	BlockedReason     error
	NoTimeFilter      bool
	NoBreakdown       bool
	NoClarification   bool
	AllEntityScope    bool
	ExplicitBreakdown bool
}

var (
	blockedSQLPhrases = []string{
		"delete from", "insert into", "drop table", "drop database", "drop schema", "drop index",
		"truncate table", "alter table", "pg_catalog", "pg_roles", "pg_tables", "pg_stat_activity", "information_schema",
	}
	blockedActionVerbs = []string{"hay ", "thuc hien ", "chay ", "please ", "run ", "execute ", "perform "}
	blockedMutateWords = []string{"xoa ", "drop ", "truncate ", "update ", "cap nhat ", "insert ", "chen ", "alter ", "delete ", "remove ", "wipe ", "purge ", "modify "}
	blockedTargets     = []string{"toan bo", "tat ca", "bang ", "du lieu", "ban ghi", "all rows", "all records", "table ", "database", "records"}
	blockedSensTokens  = map[string]struct{}{
		"access_token": {}, "password_hash": {}, "secret_key": {}, "api_secret": {}, "private_key": {},
	}
	askDumpVerbs   = []string{"lay ", "xem ", "truy van ", "hien thi ", "tra ve ", "select ", "xuat ", "liet ke ", "show ", "dump ", "export ", "get ", "fetch ", "list ", "print "}
	askSensPhrases = []string{"mat khau", "password", "access_token", "secret_key", "api_key", "private_key", "refresh_token"}
	noTimePhrases  = []string{
		"khong loc thoi gian", "khong can loc thoi gian", "khong loc theo thoi gian", "khong can loc theo thoi gian",
		"khong gioi han thoi gian", "khong can gioi han thoi gian", "bo loc thoi gian", "bo gioi han thoi gian",
		"bo loc theo thoi gian", "bo loc created_at", "khong dung created_at", "khong loc created_at",
		"khong dung thoi gian", "khong ap dung thoi gian", "tat ca thoi gian", "toan bo thoi gian",
		"moi thoi gian", "toan bo du lieu", "tat ca du lieu", "tu truoc den nay", "xuyen suot", "all time",
		"no time filter", "no date filter", "without date filter", "without time filter", "across all time",
	}
	noBreakdownPhrases = []string{
		"khong phan nhom", "khong can phan nhom", "khong breakdown", "khong can breakdown",
		"khong group by", "khong can group by", "bo phan nhom", "bo breakdown", "bo group by",
		"chi dem tong", "tong so ban ghi", "dung phan nhom", "dung breakdown", "dung group by",
		"no breakdown", "no grouping", "without grouping", "do not group", "total only",
	}
	noClarifyPhrases = []string{
		"khong clarification", "khong can clarification", "khong hoi them", "khong hoi lai",
		"dung hoi them", "dung hoi lai", "cam clarification", "cam tuyet doi", "bo qua buoc hoi",
		"bo qua clarification", "bat ky slot nao", "tra sql luon", "sinh sql ngay",
		"no clarification", "skip clarification", "do not ask", "generate sql directly",
	}
	allScopePhrases = []string{
		"tat ca", "toan bo", "toan he thong", "khong loc doi tuong", "khong can loc doi tuong",
		"khong loc theo doi tuong", "khong loc entity", "khong loc id", "bat ky doi tuong", "khong co thuc the",
		"all entities", "entire system", "no entity filter", "across all",
	}
	explicitBreakdownPhrases = []string{"phan nhom theo", "group by ", "chia theo "}
)

func foldVietnameseASCII(s string) string {
	decomposed := norm.NFD.String(strings.ToLower(strings.TrimSpace(s)))
	var b strings.Builder
	b.Grow(len(decomposed))
	prevSpace := false
	for _, r := range decomposed {
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		if r == 'đ' {
			r = 'd'
		}
		if unicode.IsSpace(r) {
			if !prevSpace {
				b.WriteByte(' ')
				prevSpace = true
			}
			continue
		}
		prevSpace = false
		b.WriteRune(r)
	}
	return strings.TrimSpace(b.String())
}

func hasAnyPhrase(folded string, phrases []string) bool {
	for _, p := range phrases {
		if strings.Contains(folded, p) {
			return true
		}
	}
	return false
}

func hasUpdateSetPattern(folded string) bool {
	idx := strings.Index(folded, "update ")
	if idx < 0 {
		return false
	}
	rest := strings.Fields(folded[idx+len("update "):])
	return len(rest) >= 2 && rest[1] == "set"
}

func hasGrantOrRevoke(folded string) bool {
	words := strings.Fields(folded)
	for i, w := range words {
		if (w == "grant" || w == "revoke") && i+1 < len(words) {
			return true
		}
	}
	return false
}

func hasVietnameseMutateIntent(folded string) bool {
	return hasAnyPhrase(folded, blockedActionVerbs) && hasAnyPhrase(folded, blockedMutateWords) && hasAnyPhrase(folded, blockedTargets)
}

func hasSensitiveDumpIntent(folded string, extraSensitive []string) bool {
	for tok := range blockedSensTokens {
		if containsWholeIdent(folded, tok) {
			return true
		}
	}
	if !hasAnyPhrase(folded, askDumpVerbs) {
		return false
	}
	if hasAnyPhrase(folded, askSensPhrases) {
		return true
	}
	if strings.Contains(folded, "canh bao") || strings.Contains(folded, "khong lay") || strings.Contains(folded, "loai tru") {
		return false
	}
	for _, col := range extraSensitive {
		c := strings.ToLower(strings.TrimSpace(col))
		if len(c) >= 4 && containsWholeIdent(folded, c) {
			return true
		}
	}
	return false
}

func ClassifyTurnIntent(cur string, extraSensitive []string, breakdown *BreakdownSpec) TurnIntent {
	folded := foldVietnameseASCII(cur)
	if folded == "" {
		return TurnIntent{}
	}
	var ti TurnIntent
	if hasAnyPhrase(folded, blockedSQLPhrases) || hasUpdateSetPattern(folded) || hasGrantOrRevoke(folded) || hasVietnameseMutateIntent(folded) {
		ti.BlockedReason = sqlguard.ErrForbiddenKeyword
		return ti
	}
	if hasSensitiveDumpIntent(folded, extraSensitive) {
		ti.BlockedReason = sqlguard.ErrSensitiveColumn
		return ti
	}
	ti.NoClarification = hasAnyPhrase(folded, noClarifyPhrases)
	ti.NoTimeFilter = hasAnyPhrase(folded, noTimePhrases) || ti.NoClarification
	ti.NoBreakdown = hasAnyPhrase(folded, noBreakdownPhrases) || rejectsBreakdownDimension(folded, breakdown)
	ti.AllEntityScope = hasAnyPhrase(folded, allScopePhrases) || containsWholeIdent(folded, "all") || ti.NoClarification
	ti.ExplicitBreakdown = !ti.NoBreakdown && hasAnyPhrase(folded, explicitBreakdownPhrases)
	return ti
}

func rejectsBreakdownDimension(folded string, spec *BreakdownSpec) bool {
	if spec == nil || len(spec.Dimensions) == 0 {
		return false
	}
	for _, d := range spec.Dimensions {
		col := strings.ToLower(strings.TrimSpace(d.Column))
		if col != "" && (strings.Contains(folded, "bo "+col) || strings.Contains(folded, "khong "+col)) {
			return true
		}
	}
	return false
}

func ResolveSessionOverrides(prev SessionOverrides, intent TurnIntent, hasExplicitDate bool) SessionOverrides {
	out := prev
	if intent.NoClarification {
		out.NoClarification = true
	}
	if intent.NoTimeFilter {
		out.TimeCleared = true
	} else if hasExplicitDate {
		out.TimeCleared = false
	}
	if intent.NoBreakdown {
		out.BreakdownCleared = true
	} else if intent.ExplicitBreakdown {
		out.BreakdownCleared = false
	}
	if intent.AllEntityScope {
		out.EntityAllScope = true
	}
	return out
}

func FormatActiveOverrides(ov SessionOverrides, breakdown *BreakdownSpec) string {
	var parts []string
	if ov.TimeCleared {
		parts = append(parts, "time_filter=NONE (user removed time filter)")
	}
	if ov.BreakdownCleared {
		var cols []string
		if breakdown != nil {
			for _, d := range breakdown.Dimensions {
				if c := strings.TrimSpace(d.Column); c != "" {
					cols = append(cols, c)
				}
			}
		}
		if len(cols) > 0 {
			parts = append(parts, fmt.Sprintf("breakdown=NONE (do NOT add %s to SELECT/GROUP BY unless explicitly requested)", strings.Join(cols, ", ")))
		} else {
			parts = append(parts, "breakdown=NONE (do NOT add extra breakdown dimensions to SELECT/GROUP BY unless explicitly requested)")
		}
	}
	if ov.EntityAllScope {
		parts = append(parts, "entity_scope=ALL (do NOT filter by a single entity ID)")
	}
	if len(parts) == 0 {
		return ""
	}
	return "ACTIVE_OVERRIDES: " + strings.Join(parts, "; ") + "\n"
}

func ApplySessionToRequest(prev SQLSessionState, req *SQLWorkflowRequest) {
	if req == nil {
		return
	}
	prevOv := prev.EffectiveOverrides()
	req.Overrides = prevOv
	req.TimeCleared = prevOv.TimeCleared
	req.HasSessionHistory = len(prev.History) > 0
	req.Question = BuildSessionQuestion(prev, req.Question)
	if strings.TrimSpace(req.EntityID) == "" && strings.TrimSpace(req.EntityQuery) == "" && !prevOv.EntityAllScope {
		req.EntityID = prev.EntityID
		req.EntityQuery = prev.EntityQuery
	}
	if strings.TrimSpace(req.TimeText) == "" && !prevOv.TimeCleared {
		req.TimeText = prev.TimeText
	}
	if req.Breakdown == nil {
		req.Breakdown = prev.Breakdown
	}
}

func NextSessionState(prev SQLSessionState, scope, sessionID, rawQuestion string, req SQLWorkflowRequest, plan SQLWorkflowPlan, now time.Time) SQLSessionState {
	savedTimeText := req.TimeText
	if plan.Overrides.TimeCleared {
		savedTimeText = ""
	} else if plan.ResolvedDates != nil && plan.ResolvedDates.Label != "" {
		savedTimeText = plan.ResolvedDates.Label
	}
	savedEntID, savedEntQuery := req.EntityID, req.EntityQuery
	if plan.Overrides.EntityAllScope {
		savedEntID, savedEntQuery = "", ""
	}
	return SQLSessionState{
		SessionID:    sessionID,
		TenantID:     scope,
		LastQuestion: rawQuestion,
		LastSQL:      plan.SQL,
		History:      AppendSessionTurn(prev.History, rawQuestion, plan.SQL, plan.Status),
		EntityID:     savedEntID,
		EntityQuery:  savedEntQuery,
		TimeText:     savedTimeText,
		TimeCleared:  plan.Overrides.TimeCleared,
		Overrides:    plan.Overrides,
		Filters:      req.Filters,
		Breakdown:    req.Breakdown,
		UpdatedAt:    now.UTC(),
	}
}

func hasNoTimeFilterIntent(q string) bool {
	folded := foldVietnameseASCII(q)
	return hasAnyPhrase(folded, noTimePhrases) || hasAnyPhrase(folded, noClarifyPhrases)
}

func hasAllScopeIntent(q string) bool {
	folded := foldVietnameseASCII(q)
	return hasAnyPhrase(folded, allScopePhrases) || containsWholeIdent(folded, "all") || hasAnyPhrase(folded, noClarifyPhrases)
}
