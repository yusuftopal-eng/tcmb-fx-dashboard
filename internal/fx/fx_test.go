package fx

import (
	"errors"
	"os"
	"testing"
	"time"

	"github.com/yusuftopal-eng/tcmb-fx-dashboard/internal/tcmb"
)

func bulletin(t *testing.T) *tcmb.Bulletin {
	t.Helper()
	data, err := os.ReadFile("../../testdata/today.xml")
	if err != nil {
		t.Fatal(err)
	}
	b, err := tcmb.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestConvert(t *testing.T) {
	b := bulletin(t)
	d := tcmb.MustDecimal
	cases := []struct {
		amount, from, to string
		side             Side
		want             string
	}{
		{"100", "USD", "TRY", ForexSelling, "5069.55"},
		{"5069.55", "TRY", "USD", ForexSelling, "100.00"},
		{"100", "USD", "EUR", ForexSelling, "91.1694"},  // 50.6955 / 55.6058
		{"1000", "JPY", "TRY", ForexSelling, "318.744"}, // quoted per 100 yen
		{"100", "USD", "USD", ForexBuying, "100.00"},
		{"100", "EUR", "TRY", BanknoteBuying, "5546.70"},
	}
	for _, c := range cases {
		got, err := Convert(b, d(c.amount), c.from, c.to, c.side)
		if err != nil || got != d(c.want) {
			t.Errorf("%s %s→%s (%s) = %v, %v; want %s", c.amount, c.from, c.to, c.side, got, err, c.want)
		}
	}
	if _, err := Convert(b, d("1"), "XYZ", "TRY", ForexSelling); !errors.Is(err, ErrUnknownCurrency) {
		t.Errorf("unknown currency: %v", err)
	}
	if _, err := Convert(b, d("1"), "RON", "TRY", BanknoteSelling); !errors.Is(err, ErrNoPrice) {
		t.Errorf("unpublished banknote rate: %v", err)
	}
}

func TestSeriesAndSummary(t *testing.T) {
	mk := func(day int, usd string) *tcmb.Bulletin {
		v := tcmb.MustDecimal(usd)
		return &tcmb.Bulletin{Date: time.Date(2026, 11, day, 0, 0, 0, 0, time.UTC), Rates: []tcmb.Rate{{Code: "USD", Unit: 1, ForexSelling: &v}}}
	}
	pts := Series([]*tcmb.Bulletin{mk(24, "50"), mk(25, "49"), mk(26, "51")}, "USD", ForexSelling)
	if len(pts) != 3 || pts[2].Date != "2026-11-26" {
		t.Fatalf("series = %v", pts)
	}
	s := Summarize(pts)
	if s.Min != tcmb.MustDecimal("49") || s.Max != tcmb.MustDecimal("51") || s.ChangePercent != 2 {
		t.Fatalf("summary = %+v", s)
	}
	if Summarize(nil) != nil || len(Series(nil, "EUR", ForexSelling)) != 0 {
		t.Fatal("empty input")
	}
}

func TestPercentChangeRounding(t *testing.T) {
	d := tcmb.MustDecimal
	if got := PercentChange(d("50.6777"), d("50.6955")); got != 0.04 {
		t.Fatal(got)
	}
	if got := PercentChange(d("100"), d("99.995")); got != -0.01 {
		t.Fatal(got)
	}
	if PercentChange(0, d("1")) != 0 {
		t.Fatal("zero base")
	}
}

func TestParseSide(t *testing.T) {
	if s, err := ParseSide(""); err != nil || s != ForexSelling {
		t.Fatal(s, err)
	}
	if _, err := ParseSide("mid"); err == nil {
		t.Fatal("expected error")
	}
}
