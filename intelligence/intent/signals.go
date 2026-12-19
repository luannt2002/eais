package intent

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/data/normalization"
)

func (s *Set) dataIn(in contracts.NormalizedInput, res contracts.Resolution, rawBG string, start, end int) bool {
	text := s.withoutCues(rawBG[start:end])
	return slices.ContainsFunc(nameRanges(res), func(r [2]int) bool { return r[0] < end && start < r[1] }) ||
		s.hasFigure(in, res, start, end) || s.asking(text) || s.metricWord(text)
}

func (s *Set) conditional(clause string, at int, others bool) bool {
	trimmed := len(clause) - len(strings.TrimLeft(clause, " "))
	return slices.ContainsFunc(spansOf(clause, s.opt.ConditionMarkers), func(sp [2]int) bool {
		if sp[0] != trimmed {
			return false
		}
		if end := firstSpan(clause[sp[1]:], s.opt.ConditionCloseMarkers); end >= 0 {
			return at < sp[1]+end
		}
		return others
	})
}

func (s *Set) consequent(in contracts.NormalizedInput, res contracts.Resolution, rawBG string, start, end int) bool {
	text := rawBG[start:end]
	return s.asking(text) || s.UnsupportedCue(text) || s.hasFigure(in, res, start, end) ||
		slices.ContainsFunc(nameRanges(res), func(r [2]int) bool { return start < r[1] && r[0] < end })
}

func ValidSignal(sig string, dimensionKnown func(string) bool) error {
	kind, arg, _ := strings.Cut(sig, ":")
	switch {
	case sig == SignalStatedValue:
		return nil
	case kind == "span" && (arg == string(contracts.ValueMoney) || arg == string(contracts.ValueQuantity) || arg == string(contracts.ValueNumber)):
		return nil
	case kind == "asked_unit" && arg != "" && dimensionKnown(arg):
		return nil
	}
	return fmt.Errorf("tín hiệu %q không hợp lệ (nhận span:<money|quantity|number>, asked_unit:<chiều đo của lexicon>)", sig)
}

func (s *Set) signalHit(sig string, in contracts.NormalizedInput, start, end int) bool {
	kind, arg, _ := strings.Cut(sig, ":")
	inRange := func(sp contracts.Span) bool { return sp.Start >= start && sp.End <= end }
	switch kind {
	case "span":
		return slices.ContainsFunc(in.Spans, func(sp contracts.Span) bool { return inRange(sp) && string(sp.Kind) == arg })
	case "asked_unit":
		return s.askedUnit(in.Raw[start:end], arg)
	}
	return false
}

func (s *Set) askedUnit(text, dimension string) bool {
	if s.opt.UnitAliases == nil {
		return false
	}
	units := slices.Clone(s.opt.UnitAliases(dimension))
	slices.SortStableFunc(units, func(a, b string) int { return len(b) - len(a) })
	for _, q := range s.opt.QuantityMarkers {
		for _, sp := range normalization.PhraseSpans(text, q) {
			rest, eaten := text[sp[1]:], false
			for {
				trimmed := strings.TrimLeft(rest, " ")
				if n := leadingAlias(trimmed, units); n > 0 {
					rest, eaten = trimmed[n:], true
					break
				}
				w := leadingWord(trimmed)
				if w == "" || !normalization.HasNumberWord(w) {
					break
				}
				rest, eaten = trimmed[len(w):], true
			}
			if eaten && s.moneyPhraseEnds(rest) {
				return true
			}
		}
	}
	return false
}

func leadingAlias(text string, aliases []string) int {
	for _, a := range aliases {
		if sp := normalization.PhraseSpans(text, a); len(sp) > 0 && sp[0][0] == 0 {
			return sp[0][1]
		}
	}
	return 0
}

func leadingWord(text string) string {
	end := 0
	for end < len(text) {
		r, n := utf8.DecodeRuneInString(text[end:])
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.Is(unicode.Mn, r) {
			break
		}
		end += n
	}
	return text[:end]
}

func (s *Set) moneyPhraseEnds(rest string) bool {
	tail := rest
	for _, c := range clauseSpans(rest) {
		tail = rest[c[0]:c[1]]
		break
	}
	trimmed := strings.TrimLeft(tail, " ")
	w := leadingWord(trimmed)
	return w == "" || s.isNeutral(w) || normalization.HasNumberWord(w) || s.onlyMarkers(trimmed, s.askMarkers)
}

func (s *Set) asking(text string) bool {
	text = s.withoutCues(text)
	return slices.ContainsFunc(s.askMarkers, func(m string) bool { return normalization.ContainsPhrase(text, m) })
}

func (s *Set) withoutCues(text string) string {
	if len(s.cues) == 0 {
		return text
	}
	return maskRanges(text, spansOf(text, s.cues))
}

func spansOf(text string, phrases []string) (out [][2]int) {
	for _, p := range phrases {
		out = append(out, normalization.PhraseSpans(text, p)...)
	}
	return out
}

func (s *Set) hasSourceName(text string) bool {
	return s.opt.SourceNames != nil && len(spansOf(text, s.opt.SourceNames(""))) > 0
}

func (s *Set) meaningOptions() []string {
	return slices.Clone(s.meaningOpts)
}
