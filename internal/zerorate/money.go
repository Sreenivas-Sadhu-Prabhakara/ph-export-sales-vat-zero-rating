package zerorate

import (
	"fmt"
	"math/big"
	"regexp"
	"strconv"
	"strings"
)

// Minor is an amount in hundredths of its currency: centavos for pesos, cents
// for dollars or euros. A currency with no minor unit (yen, won) is typed as a
// whole number and stored times one hundred, so every amount in the tool has
// the same unit and no amount is ever a binary float.
type Minor int64

// Rate is an exchange rate in millionths of a peso per one unit of the foreign
// currency: 58.123456 PHP per USD is stored as 58123456. Six decimals is more
// than any bank or BSP reference rate prints.
type Rate int64

const rateScale = 1_000_000

var (
	plainNumber   = regexp.MustCompile(`^[0-9]+(\.[0-9]+)?$`)
	westernGroups = regexp.MustCompile(`^[0-9]{1,3}(,[0-9]{3})+(\.[0-9]+)?$`)
	indianGroups  = regexp.MustCompile(`^[0-9]{1,2}(,[0-9]{2})*,[0-9]{3}(\.[0-9]+)?$`)
)

// ParseAmount reads a typed amount into hundredths. A comma is accepted only
// as a well-formed thousands separator, international (1,234,567.89) or Indian
// (12,34,567.89) grouping; anything else ("1,5", "1,00,00", "80,50") is refused
// and the message repeats what was typed, because stripping the commas would
// turn a decimal comma into a number a hundred times too large.
//
// An empty string is an error: a blank is not zero. Callers that allow a blank
// check for it before calling.
func ParseAmount(raw string) (Minor, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "₱")
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, fmt.Errorf("no amount was typed")
	}
	if strings.HasPrefix(s, "-") {
		return 0, fmt.Errorf("%q is negative: this tool takes amounts as positive figures", raw)
	}
	if strings.Contains(s, ",") {
		if !westernGroups.MatchString(s) && !indianGroups.MatchString(s) {
			return 0, fmt.Errorf("%q has a comma that is not a thousands separator: type 1,234.50 or 1234.50, with a full stop for decimals", raw)
		}
		s = strings.ReplaceAll(s, ",", "")
	}
	if !plainNumber.MatchString(s) {
		return 0, fmt.Errorf("%q is not an amount: use digits and at most one full stop", raw)
	}
	whole, frac, _ := strings.Cut(s, ".")
	if len(frac) > 2 {
		return 0, fmt.Errorf("%q has more than two decimals: amounts are kept to the centavo or cent", raw)
	}
	for len(frac) < 2 {
		frac += "0"
	}
	if len(whole) > 15 {
		return 0, fmt.Errorf("%q is too large for this tool", raw)
	}
	w, err := strconv.ParseInt(whole, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%q is not an amount", raw)
	}
	f, _ := strconv.ParseInt(frac, 10, 64)
	return Minor(w*100 + f), nil
}

// ParseRate reads an exchange rate (pesos per one foreign unit) to six
// decimals. Commas are refused outright: no exchange rate needs one.
func ParseRate(raw string) (Rate, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, fmt.Errorf("no exchange rate was typed")
	}
	if !plainNumber.MatchString(s) {
		return 0, fmt.Errorf("%q is not an exchange rate: type it like 58.1234, digits and one full stop, no comma", raw)
	}
	whole, frac, _ := strings.Cut(s, ".")
	if len(frac) > 6 {
		return 0, fmt.Errorf("%q has more than six decimals", raw)
	}
	for len(frac) < 6 {
		frac += "0"
	}
	if len(whole) > 6 {
		return 0, fmt.Errorf("%q is too large to be pesos per unit of a currency", raw)
	}
	w, _ := strconv.ParseInt(whole, 10, 64)
	f, _ := strconv.ParseInt(frac, 10, 64)
	r := Rate(w*rateScale + f)
	if r == 0 {
		return 0, fmt.Errorf("an exchange rate of zero is not a rate")
	}
	return r, nil
}

// String prints hundredths with thousands separators and two decimals.
func (m Minor) String() string {
	neg := m < 0
	v := int64(m)
	if neg {
		v = -v
	}
	whole := strconv.FormatInt(v/100, 10)
	var b strings.Builder
	for i, c := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	out := fmt.Sprintf("%s.%02d", b.String(), v%100)
	if neg {
		return "-" + out
	}
	return out
}

// String prints a rate with its six decimals, trailing zeros kept to four.
func (r Rate) String() string {
	s := fmt.Sprintf("%d.%06d", int64(r)/rateScale, int64(r)%rateScale)
	for strings.HasSuffix(s, "0") && len(s)-strings.Index(s, ".") > 5 {
		s = s[:len(s)-1]
	}
	return s
}

// ToPeso converts a foreign amount in hundredths at a rate to centavos,
// rounding half up once, in exact integer arithmetic.
func ToPeso(fc Minor, r Rate) Minor {
	n := new(big.Int).Mul(big.NewInt(int64(fc)), big.NewInt(int64(r)))
	return Minor(divHalfUp(n, big.NewInt(rateScale)).Int64())
}

// Share returns amount × num / den rounded half up, exactly. It is how input
// VAT is split in proportion to sales. A zero denominator gives zero; callers
// refuse to compute before that can happen.
func Share(amount, num, den Minor) Minor {
	if den == 0 {
		return 0
	}
	n := new(big.Int).Mul(big.NewInt(int64(amount)), big.NewInt(int64(num)))
	return Minor(divHalfUp(n, big.NewInt(int64(den))).Int64())
}

// divHalfUp divides two non-negative integers, rounding a remainder of
// exactly one half upwards.
func divHalfUp(n, d *big.Int) *big.Int {
	q, r := new(big.Int).QuoRem(n, d, new(big.Int))
	if new(big.Int).Mul(r, big.NewInt(2)).Cmp(d) >= 0 {
		q.Add(q, big.NewInt(1))
	}
	return q
}
