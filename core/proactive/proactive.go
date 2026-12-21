package proactive

import "sort"

type Tier int

const (
	TierRead Tier = iota + 1
	TierDraft
	TierCommitment
	TierFinancialLegal
)

type Certainty int

const (
	CertLow Certainty = iota
	CertMedium
	CertHigh
)

type AmbiguityType int

const (
	AmbConflict AmbiguityType = iota + 1
	AmbMissingRequired
	AmbUnclearReference
	AmbVagueIntent
	AmbVagueValue
)

type Ambiguity struct {
	Type    AmbiguityType
	Key     string
	Detail  string
	Options []string
}

type Mode string

const (
	AutoRun                Mode = "auto_run"
	AutoRunWithAssumptions Mode = "auto_run_with_assumptions"
	AskFirst               Mode = "ask_first"
	RequireConfirm         Mode = "require_confirm"
	RequireFourEyes        Mode = "require_four_eyes"
)

type Question struct {
	Type         AmbiguityType
	Key          string
	Text         string
	QuickOptions []string
}

type Decision struct {
	Mode        Mode
	Question    *Question
	Assumptions []string
}

type Input struct {
	Tier        Tier
	Certainty   Certainty
	Ambiguities []Ambiguity
}

func ActionTier(action string, table map[string]Tier) Tier {
	if t, ok := table[action]; ok {
		return t
	}
	return TierFinancialLegal
}

func Decide(in Input) Decision {
	amb := append([]Ambiguity(nil), in.Ambiguities...)
	sort.SliceStable(amb, func(i, j int) bool { return amb[i].Type < amb[j].Type })

	ask := func(a Ambiguity) Decision {
		return Decision{Mode: AskFirst, Question: &Question{
			Type: a.Type, Key: a.Key, Text: a.Detail, QuickOptions: append([]string(nil), a.Options...)}}
	}
	if len(amb) > 0 && amb[0].Type == AmbConflict {
		return ask(amb[0])
	}
	if in.Tier >= TierCommitment {
		if len(amb) > 0 {
			return ask(amb[0])
		}
		if in.Tier == TierFinancialLegal {
			return Decision{Mode: RequireFourEyes}
		}
		return Decision{Mode: RequireConfirm}
	}

	if len(amb) == 0 {
		return Decision{Mode: AutoRun}
	}
	if amb[0].Type == AmbMissingRequired && in.Certainty == CertLow {
		return ask(amb[0])
	}
	if in.Certainty == CertLow && amb[0].Type == AmbUnclearReference {
		return ask(amb[0])
	}
	d := Decision{Mode: AutoRunWithAssumptions}
	for _, a := range amb {
		d.Assumptions = append(d.Assumptions, a.Detail)
	}
	return d
}
