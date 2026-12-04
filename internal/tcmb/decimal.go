package tcmb

import (
	"fmt"
	"strconv"
	"strings"
)

// Scale is the number of decimal places kept. TCMB publishes at most 5 (e.g. 0.03770 KRW).
const Scale = 6

const unit = 1_000_000

// Decimal is a fixed-point number with six decimal places. Money is never stored as float64 here,
// so 0.1 + 0.2 really is 0.3 and comparisons with published rates are exact.
type Decimal int64

// ParseDecimal parses "50.6955", "0.03770" or "1335". Only '.' is accepted as the separator, as in TCMB's XML.
func ParseDecimal(s string) (Decimal, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, fmt.Errorf("empty decimal")
	}
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	whole, frac, _ := strings.Cut(s, ".")
	if whole == "" || len(frac) > Scale || strings.ContainsAny(whole+frac, "+-") {
		return 0, fmt.Errorf("invalid decimal %q", s)
	}
	w, err := strconv.ParseInt(whole, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid decimal %q: %w", s, err)
	}
	f := int64(0)
	if frac != "" {
		if f, err = strconv.ParseInt(frac+strings.Repeat("0", Scale-len(frac)), 10, 64); err != nil {
			return 0, fmt.Errorf("invalid decimal %q: %w", s, err)
		}
	}
	d := Decimal(w*unit + f)
	if neg {
		d = -d
	}
	return d, nil
}

// MustDecimal is for constants in tests and examples.
func MustDecimal(s string) Decimal {
	d, err := ParseDecimal(s)
	if err != nil {
		panic(err)
	}
	return d
}

// Float returns the value as float64, for charts and percentages only.
func (d Decimal) Float() float64 { return float64(d) / unit }

// String formats with the minimum number of decimals (at least 2): 50.6955, 1335.00.
func (d Decimal) String() string {
	sign := ""
	v := int64(d)
	if v < 0 {
		sign, v = "-", -v
	}
	frac := strings.TrimRight(fmt.Sprintf("%06d", v%unit), "0")
	for len(frac) < 2 {
		frac += "0"
	}
	return fmt.Sprintf("%s%d.%s", sign, v/unit, frac)
}

// MarshalJSON encodes as a JSON number with full precision.
func (d Decimal) MarshalJSON() ([]byte, error) { return []byte(d.String()), nil }

// UnmarshalJSON accepts a JSON number or string.
func (d *Decimal) UnmarshalJSON(b []byte) error {
	v, err := ParseDecimal(strings.Trim(string(b), `"`))
	if err != nil {
		return err
	}
	*d = v
	return nil
}
