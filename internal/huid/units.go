package huid

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Weights are whole milligrams and money whole paise, both int64. No float
// touches either.

var (
	groupIntl   = regexp.MustCompile(`^\d{1,3}(,\d{3})+$`)
	groupIndian = regexp.MustCompile(`^\d{1,2}(,\d{2})*,\d{3}$`)
	digits      = regexp.MustCompile(`^\d+$`)
)

// parseScaled reads a non-negative decimal typed by a person into an integer
// of 10^scale units. A comma is accepted only as a well-formed thousands
// separator (100,000 or the Indian 1,00,000); anything else is refused rather
// than guessed, because "1,5" read as 15 is a tenfold error. More decimal
// places than the unit holds are refused, never rounded away.
func parseScaled(raw string, scale int, what string) (int64, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, fmt.Errorf("%s is empty", what)
	}
	whole, frac, hasDot := strings.Cut(s, ".")
	if hasDot && strings.Contains(frac, ".") {
		return 0, fmt.Errorf("%s %q has more than one decimal point", what, raw)
	}
	if strings.Contains(whole, ",") {
		if !groupIntl.MatchString(whole) && !groupIndian.MatchString(whole) {
			return 0, fmt.Errorf("%s %q: a comma is read only as a thousands separator (1,00,000 or 100,000); use a full stop for decimals", what, raw)
		}
		whole = strings.ReplaceAll(whole, ",", "")
	}
	if whole == "" {
		whole = "0"
	}
	if !digits.MatchString(whole) || (hasDot && frac != "" && !digits.MatchString(frac)) {
		return 0, fmt.Errorf("%s %q is not a number", what, raw)
	}
	if strings.Contains(frac, ",") || len(frac) > scale {
		return 0, fmt.Errorf("%s %q has more than %d decimal places", what, raw, scale)
	}
	frac += strings.Repeat("0", scale-len(frac))
	if len(whole) > 12 {
		return 0, fmt.Errorf("%s %q is too large", what, raw)
	}
	n, err := strconv.ParseInt(whole+frac, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%s %q is not a number", what, raw)
	}
	return n, nil
}

// ParseGrams reads "12.5" or "12.500" grams as milligrams. A comma is refused
// outright: on a jeweller's scale "3,240" is as likely 3.240 g as 3240 g, and
// the second reading is a thousandfold error.
func ParseGrams(raw string) (int64, error) {
	if strings.Contains(raw, ",") {
		return 0, fmt.Errorf("weight %q has a comma: type grams with a full stop, like 3.240", raw)
	}
	return parseScaled(raw, 3, "weight")
}

// ParseRupees reads "75" or "1,00,000.50" rupees as paise.
func ParseRupees(raw string) (int64, error) { return parseScaled(raw, 2, "amount") }

// Grams formats milligrams as "12.500 g".
func Grams(mg int64) string { return fmt.Sprintf("%d.%03d g", mg/1000, mg%1000) }

// Rupees formats paise as "Rs 1,00,000.50" with Indian grouping.
func Rupees(p int64) string {
	neg := p < 0
	if neg {
		p = -p
	}
	s := strconv.FormatInt(p/100, 10)
	if len(s) > 3 {
		head, tail := s[:len(s)-3], s[len(s)-3:]
		var parts []string
		for len(head) > 2 {
			parts = append([]string{head[len(head)-2:]}, parts...)
			head = head[:len(head)-2]
		}
		parts = append([]string{head}, parts...)
		s = strings.Join(parts, ",") + "," + tail
	}
	out := fmt.Sprintf("Rs %s.%02d", s, p%100)
	if neg {
		return "-" + out
	}
	return out
}

// NormaliseHUID strips spaces and hyphens and upper-cases. It does not repair
// anything else.
func NormaliseHUID(raw string) string {
	r := strings.NewReplacer(" ", "", "-", "", "\t", "")
	return strings.ToUpper(r.Replace(strings.TrimSpace(raw)))
}

var huidShape = regexp.MustCompile(`^[A-Z0-9]{6}$`)

// CheckHUID returns the normalised code, or an error naming what was typed.
// Shape only: BIS publishes no check digit, so a well-shaped code can still be
// the wrong one. Only the BIS Care app can say whether it is real.
func CheckHUID(raw string) (string, error) {
	h := NormaliseHUID(raw)
	if !huidShape.MatchString(h) {
		return "", fmt.Errorf("HUID %q is not six letters or digits", raw)
	}
	return h, nil
}

// LookAlike folds characters that are easy to misread on a 10x loupe, so
// AB1O23 and AB1023 can be put side by side for a person to look at.
func LookAlike(h string) string {
	return strings.NewReplacer("O", "0", "Q", "0", "D", "0", "I", "1", "L", "1", "S", "5", "B", "8", "Z", "2").Replace(h)
}

// KeyOf folds a tag or name for matching: case, spaces and punctuation go,
// so "B-101" and "b 101" are the same tag.
func KeyOf(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r > 127 {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// Date is a calendar date "YYYY-MM-DD" as the person asserted it.
type Date = string

// CheckDate validates a typed date. Blank means today, taken now.
func CheckDate(raw string, today Date) (Date, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return today, nil
	}
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return "", fmt.Errorf("date %q is not YYYY-MM-DD", raw)
	}
	d := t.Format("2006-01-02")
	if d > today {
		return "", fmt.Errorf("date %s is after today (%s)", d, today)
	}
	return d, nil
}

// DaysBetween counts whole days from a to b.
func DaysBetween(a, b Date) int {
	ta, err1 := time.Parse("2006-01-02", a)
	tb, err2 := time.Parse("2006-01-02", b)
	if err1 != nil || err2 != nil {
		return 0
	}
	return int(tb.Sub(ta).Hours() / 24)
}
