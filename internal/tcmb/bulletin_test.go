package tcmb

import (
	"os"
	"testing"
	"time"
)

func loadFixture(t *testing.T) *Bulletin {
	t.Helper()
	data, err := os.ReadFile("../../testdata/today.xml")
	if err != nil {
		t.Fatal(err)
	}
	b, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestParseRealBulletin(t *testing.T) {
	b := loadFixture(t)
	if b.Day() != "2026-11-27" || b.Number != "2026/224" {
		t.Fatalf("date/number = %s %s", b.Day(), b.Number)
	}
	if got := [4]string{b.Rates[0].Code, b.Rates[1].Code, b.Rates[2].Code, b.Rates[3].Code}; got != [4]string{"USD", "EUR", "GBP", "CHF"} {
		t.Fatalf("featured currencies first, got %v", got)
	}
	usd, _ := b.Rate("USD")
	if *usd.ForexSelling != MustDecimal("50.6955") || *usd.BanknoteBuying != MustDecimal("50.5689") || usd.NameTR != "ABD DOLARI" {
		t.Fatalf("USD = %+v", usd)
	}
	jpy, _ := b.Rate("JPY")
	if jpy.Unit != 100 {
		t.Fatalf("JPY unit = %d", jpy.Unit)
	}
	ron, _ := b.Rate("RON")
	if ron.ForexSelling == nil || ron.BanknoteBuying != nil {
		t.Fatal("RON: empty banknote elements must be nil, forex present")
	}
	xdr, _ := b.Rate("XDR")
	if xdr.ForexSelling != nil || xdr.NameTR != "ÖZEL ÇEKME HAKKI (SDR)" {
		t.Fatalf("XDR = %+v (self-closing tags are nil, names trimmed)", xdr)
	}
}

func TestParseRejectsBadInput(t *testing.T) {
	for name, doc := range map[string]string{
		"not xml":    "<html>",
		"no date":    `<Tarih_Date><Currency CurrencyCode="USD"><Unit>1</Unit></Currency></Tarih_Date>`,
		"empty":      `<Tarih_Date Tarih="27.11.2026"></Tarih_Date>`,
		"bad unit":   `<Tarih_Date Tarih="27.11.2026"><Currency CurrencyCode="USD"><Unit>x</Unit></Currency></Tarih_Date>`,
		"bad number": `<Tarih_Date Tarih="27.11.2026"><Currency CurrencyCode="USD"><Unit>1</Unit><ForexBuying>1,5</ForexBuying></Currency></Tarih_Date>`,
	} {
		if _, err := Parse([]byte(doc)); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
}

func TestArchivePath(t *testing.T) {
	if got := ArchivePath(time.Date(2026, 3, 5, 0, 0, 0, 0, time.UTC)); got != "202603/05032026.xml" {
		t.Fatal(got)
	}
}
