package normalization

import (
	"errors"
	"math/big"
	"strings"
	"unicode"
)

var (
	ErrNoNumber  = errors.New("normalizer: không tìm thấy số")
	ErrBadNumber = errors.New("normalizer: số không hợp lệ hoặc mơ hồ")
	ErrBadRange  = errors.New("normalizer: khoảng số không hợp lệ")
)

var moneyUnits = []struct {
	word string
	mult int64
}{
	{"triệu", 1_000_000}, {"trieu", 1_000_000}, {"tr", 1_000_000}, {"củ", 1_000_000}, {"cu", 1_000_000},
	{"tỷ", 1_000_000_000}, {"tỉ", 1_000_000_000}, {"ty", 1_000_000_000},
	{"nghìn", 1_000}, {"ngàn", 1_000}, {"nghin", 1_000}, {"k", 1_000},
	{"đồng", 1}, {"dong", 1}, {"vnd", 1}, {"đ", 1},
}

type MoneyResult struct {
	VND     int64
	HadUnit bool
	Mult    int64
}

func ParseMoneyVND(s string) (MoneyResult, error) { return parseMoney(s, 0) }

func parseMoney(s string, defaultMult int64) (MoneyResult, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	i := strings.IndexFunc(s, unicode.IsDigit)
	if i < 0 {
		return MoneyResult{}, ErrNoNumber
	}
	j := i
	for j < len(s) && (isDigitByte(s[j]) || s[j] == '.' || s[j] == ',') {
		j++
	}
	numStr := strings.TrimRight(s[i:j], ".,")
	rest := strings.TrimSpace(s[i+len(numStr):])

	mult, hadUnit, after := int64(1), false, rest
	for _, u := range moneyUnits {
		if strings.HasPrefix(rest, u.word) && boundaryOK(rest[len(u.word):]) {
			mult, hadUnit, after = u.mult, true, rest[len(u.word):]
			break
		}
	}
	if !hadUnit && defaultMult > 0 {
		mult, hadUnit = defaultMult, true
	}

	num, err := parseNumber(numStr, mult >= 1000)
	if err != nil {
		return MoneyResult{}, err
	}
	val := new(big.Rat).Mul(num, new(big.Rat).SetInt64(mult))

	if hadUnit && mult >= 1000 {
		after = strings.TrimSpace(after)

		k := 0
		for k < len(after) && isDigitByte(after[k]) {
			k++
		}
		if k > 0 {
			frac, ok := new(big.Rat).SetString("0." + after[:k])
			if ok {
				val.Add(val, new(big.Rat).Mul(frac, new(big.Rat).SetInt64(mult)))
			}
			after = strings.TrimSpace(after[k:])
		}
		if strings.HasPrefix(after, "rưỡi") || strings.HasPrefix(after, "ruoi") || strings.HasPrefix(after, "rưởi") {

			val.Add(val, new(big.Rat).Mul(big.NewRat(1, 2), new(big.Rat).SetInt64(mult)))
		}
	}

	q := new(big.Int).Div(new(big.Int).Add(new(big.Int).Mul(val.Num(), big.NewInt(2)), val.Denom()),
		new(big.Int).Mul(val.Denom(), big.NewInt(2)))
	if !q.IsInt64() {
		return MoneyResult{}, ErrBadNumber
	}
	return MoneyResult{VND: q.Int64(), HadUnit: hadUnit, Mult: mult}, nil
}

func parseNumber(s string, decimalWithUnit bool) (*big.Rat, error) {
	if s == "" {
		return nil, ErrNoNumber
	}
	sepCount, lastSep := 0, -1
	var sepChar byte
	for idx := 0; idx < len(s); idx++ {
		if s[idx] == '.' || s[idx] == ',' {
			if sepCount > 0 && s[idx] != sepChar {
				return nil, ErrBadNumber
			}
			sepChar = s[idx]
			sepCount++
			lastSep = idx
		}
	}
	switch {
	case sepCount == 0:
		return ratFrom(s)
	case sepCount >= 2 || (!decimalWithUnit && len(s)-lastSep-1 == 3):

		groups := strings.Split(s, string(sepChar))
		for gi, g := range groups {
			if g == "" || (gi > 0 && len(g) != 3) {
				return nil, ErrBadNumber
			}
		}
		return ratFrom(strings.Join(groups, ""))
	default:
		return ratFrom(strings.Replace(s, string(sepChar), ".", 1))
	}
}

func ratFrom(s string) (*big.Rat, error) {
	r, ok := new(big.Rat).SetString(s)
	if !ok {
		return nil, ErrBadNumber
	}
	return r, nil
}

func isDigitByte(b byte) bool { return b >= '0' && b <= '9' }

func boundaryOK(tail string) bool {
	if tail == "" {
		return true
	}
	for _, r := range tail {
		return !unicode.IsLetter(r)
	}
	return true
}

var rangeSeps = []string{" tới ", " đến ", " toi ", " den ", "–", "—", "~", "-"}

func splitRange(s string) (string, string, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.TrimPrefix(s, "từ ")
	s = strings.TrimPrefix(s, "tu ")
	for _, sep := range rangeSeps {
		if idx := strings.Index(s, sep); idx > 0 {
			return strings.TrimSpace(s[:idx]), strings.TrimSpace(s[idx+len(sep):]), true
		}
	}
	return s, "", false
}

func ParseMoneyRange(s string) (lo, hi int64, err error) {
	l, r, ok := splitRange(s)
	if !ok {
		m, e := ParseMoneyVND(l)
		return m.VND, m.VND, e
	}
	right, err := ParseMoneyVND(r)
	if err != nil {
		return 0, 0, err
	}
	var left MoneyResult
	if right.HadUnit {
		left, err = parseMoney(l, right.Mult)
	} else {
		left, err = ParseMoneyVND(l)
	}
	if err != nil {
		return 0, 0, err
	}
	if left.VND > right.VND {
		return 0, 0, ErrBadRange
	}
	return left.VND, right.VND, nil
}

func ParseIntRange(s string) (lo, hi int, err error) {
	l, r, ok := splitRange(s)
	a, err := leadingInt(l)
	if err != nil {
		return 0, 0, err
	}
	if !ok {
		return a, a, nil
	}
	b, err := leadingInt(r)
	if err != nil {
		return 0, 0, err
	}
	if a > b {
		return 0, 0, ErrBadRange
	}
	return a, b, nil
}

func leadingInt(s string) (int, error) {
	i := strings.IndexFunc(s, unicode.IsDigit)
	if i < 0 {
		return 0, ErrNoNumber
	}
	n, j := 0, i
	for j < len(s) && isDigitByte(s[j]) {
		n = n*10 + int(s[j]-'0')
		if n > 1_000_000 {
			return 0, ErrBadNumber
		}
		j++
	}
	return n, nil
}

func FindMoney(text string, minVND int64) (MoneyResult, bool) {
	for i := 0; i < len(text); i++ {
		if !isDigitByte(text[i]) {
			continue
		}
		if i > 0 && (isDigitByte(text[i-1]) || text[i-1] == '.' || text[i-1] == ',') {
			continue
		}
		m, err := ParseMoneyVND(text[i:])
		if err == nil && m.HadUnit && m.VND >= minVND {
			return m, true
		}
	}
	return MoneyResult{}, false
}
