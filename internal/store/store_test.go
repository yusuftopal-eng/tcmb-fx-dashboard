package store

import (
	"testing"
	"time"

	"github.com/yusuftopal-eng/tcmb-fx-dashboard/internal/tcmb"
)

func day(d int) time.Time { return time.Date(2026, 11, d, 0, 0, 0, 0, time.UTC) }

func TestStorePersistsAcrossOpen(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Latest(); err != ErrEmpty {
		t.Fatalf("empty store: %v", err)
	}
	v := tcmb.MustDecimal("50.6955")
	for _, d := range []int{27, 25, 26} {
		if err := s.Put(&tcmb.Bulletin{Date: day(d), Number: "x", Rates: []tcmb.Rate{{Code: "USD", Unit: 1, ForexSelling: &v}}}); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.MarkMissing(day(23)); err != nil {
		t.Fatal(err)
	}

	reopened, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	latest, prev, err := reopened.Latest()
	if err != nil || latest.Day() != "2026-11-27" || prev.Day() != "2026-11-26" {
		t.Fatalf("latest=%v prev=%v err=%v", latest, prev, err)
	}
	if got := reopened.Range(day(25), day(26)); len(got) != 2 || got[0].Day() != "2026-11-25" {
		t.Fatalf("range = %v", got)
	}
	if !reopened.Known(day(23)) || reopened.Known(day(24)) || reopened.Len() != 3 {
		t.Fatal("known/len after reopen")
	}
	usd, _ := latest.Rate("USD")
	if *usd.ForexSelling != v {
		t.Fatalf("decimal lost precision: %v", usd.ForexSelling)
	}
}
