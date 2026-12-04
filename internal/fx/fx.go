// Package fx derives conversions, series and changes from bulletins.
package fx

import (
	"errors"
	"fmt"
	"math/big"
	"time"

	"github.com/yusuftopal-eng/tcmb-fx-dashboard/internal/tcmb"
)

// Side selects which published price is used.
type Side string

const (
	ForexBuying     Side = "forexBuying"
	ForexSelling    Side = "forexSelling"
	BanknoteBuying  Side = "banknoteBuying"
	BanknoteSelling Side = "banknoteSelling"
)

// ParseSide validates a side name; empty means forex selling, the rate most commonly quoted.
func ParseSide(s string) (Side, error) {
	switch Side(s) {
	case "":
		return ForexSelling, nil
	case ForexBuying, ForexSelling, BanknoteBuying, BanknoteSelling:
		return Side(s), nil
	}
	return "", fmt.Errorf("unknown side %q", s)
}

// Price returns the side's price for one unit of the currency (dividing by Unit, so JPY is per 1 yen).
func Price(r tcmb.Rate, side Side) (*big.Rat, bool) {
	var p *tcmb.Decimal
	switch side {
	case ForexBuying:
		p = r.ForexBuying
	case ForexSelling:
		p = r.ForexSelling
	case BanknoteBuying:
		p = r.BanknoteBuying
	case BanknoteSelling:
		p = r.BanknoteSelling
	}
	if p == nil || *p <= 0 {
		return nil, false
	}
	return big.NewRat(int64(*p), int64(r.Unit)*1_000_000), true
}

var (
	ErrUnknownCurrency = errors.New("unknown currency")
	ErrNoPrice         = errors.New("rate not published for this side")
)

// lookup returns the lira price of one unit of code; TRY itself is always 1.
func lookup(b *tcmb.Bulletin, code string, side Side) (*big.Rat, error) {
	if code == "TRY" {
		return big.NewRat(1, 1), nil
	}
	r, ok := b.Rate(code)
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrUnknownCurrency, code)
	}
	p, ok := Price(r, side)
	if !ok {
		return nil, fmt.Errorf("%w: %s %s", ErrNoPrice, code, side)
	}
	return p, nil
}

// Convert converts amount from one currency to another through the lira, using exact rational arithmetic,
// and rounds the result to 4 decimals.
func Convert(b *tcmb.Bulletin, amount tcmb.Decimal, from, to string, side Side) (tcmb.Decimal, error) {
	pf, err := lookup(b, from, side)
	if err != nil {
		return 0, err
	}
	pt, err := lookup(b, to, side)
	if err != nil {
		return 0, err
	}
	v := new(big.Rat).SetFrac64(int64(amount), 1_000_000)
	v.Mul(v, pf).Quo(v, pt)
	return roundRat(v, 4), nil
}

func roundRat(r *big.Rat, places int) tcmb.Decimal {
	s := r.FloatString(places)
	d, err := tcmb.ParseDecimal(s)
	if err != nil {
		panic(err) // FloatString always yields a valid decimal
	}
	return d
}

// Point is one value of a time series.
type Point struct {
	Date  string       `json:"date"`
	Value tcmb.Decimal `json:"value"`
}

// Series returns a currency's price per Unit over the given bulletins (oldest first), skipping days without it.
func Series(bulletins []*tcmb.Bulletin, code string, side Side) []Point {
	out := make([]Point, 0, len(bulletins))
	for _, b := range bulletins {
		r, ok := b.Rate(code)
		if !ok {
			continue
		}
		if p := field(r, side); p != nil {
			out = append(out, Point{Date: b.Day(), Value: *p})
		}
	}
	return out
}

func field(r tcmb.Rate, side Side) *tcmb.Decimal {
	switch side {
	case ForexBuying:
		return r.ForexBuying
	case ForexSelling:
		return r.ForexSelling
	case BanknoteBuying:
		return r.BanknoteBuying
	case BanknoteSelling:
		return r.BanknoteSelling
	}
	return nil
}

// Summary describes a series: first/last values, change and range.
type Summary struct {
	From          string       `json:"from"`
	To            string       `json:"to"`
	First         tcmb.Decimal `json:"first"`
	Last          tcmb.Decimal `json:"last"`
	Min           tcmb.Decimal `json:"min"`
	Max           tcmb.Decimal `json:"max"`
	ChangePercent float64      `json:"changePercent"`
}

// Summarize returns nil for an empty series.
func Summarize(points []Point) *Summary {
	if len(points) == 0 {
		return nil
	}
	s := &Summary{From: points[0].Date, To: points[len(points)-1].Date, First: points[0].Value, Last: points[len(points)-1].Value}
	s.Min, s.Max = s.First, s.First
	for _, p := range points {
		s.Min, s.Max = min(s.Min, p.Value), max(s.Max, p.Value)
	}
	s.ChangePercent = PercentChange(s.First, s.Last)
	return s
}

// PercentChange returns (b-a)/a*100 rounded to 2 decimals.
func PercentChange(a, b tcmb.Decimal) float64 {
	if a == 0 {
		return 0
	}
	v := float64(b-a) / float64(a) * 100
	return float64(int64(v*100+sign(v)*0.5)) / 100
}

func sign(v float64) float64 {
	if v < 0 {
		return -1
	}
	return 1
}

// Since returns the start date for a range ending at `to`.
func Since(to time.Time, days int) time.Time { return to.AddDate(0, 0, -days) }
