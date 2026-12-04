// Package tcmb reads the Central Bank of the Republic of Türkiye's indicative exchange rate bulletins.
package tcmb

import (
	"encoding/xml"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Rate is one currency in a bulletin. Prices are in Turkish lira per Unit of the currency
// (JPY is quoted per 100 yen). A nil price means TCMB did not publish it (e.g. banknote rates for RUB).
type Rate struct {
	Code            string   `json:"code"`
	Unit            int      `json:"unit"`
	NameTR          string   `json:"nameTr"`
	NameEN          string   `json:"nameEn"`
	ForexBuying     *Decimal `json:"forexBuying"`
	ForexSelling    *Decimal `json:"forexSelling"`
	BanknoteBuying  *Decimal `json:"banknoteBuying"`
	BanknoteSelling *Decimal `json:"banknoteSelling"`
}

// Bulletin is one day's published rates.
type Bulletin struct {
	// Date is the bulletin date (00:00 UTC of that calendar day). TCMB publishes it around 15:30 Türkiye time.
	Date   time.Time `json:"date"`
	Number string    `json:"number"`
	Rates  []Rate    `json:"rates"`
}

// Day returns the bulletin date as YYYY-MM-DD.
func (b *Bulletin) Day() string { return b.Date.Format(time.DateOnly) }

// Rate looks up a currency by ISO code.
func (b *Bulletin) Rate(code string) (Rate, bool) {
	for _, r := range b.Rates {
		if r.Code == code {
			return r, true
		}
	}
	return Rate{}, false
}

type xmlBulletin struct {
	Tarih      string        `xml:"Tarih,attr"`
	Date       string        `xml:"Date,attr"`
	BultenNo   string        `xml:"Bulten_No,attr"`
	Currencies []xmlCurrency `xml:"Currency"`
}

type xmlCurrency struct {
	Code            string `xml:"CurrencyCode,attr"`
	Unit            string `xml:"Unit"`
	Isim            string `xml:"Isim"`
	CurrencyName    string `xml:"CurrencyName"`
	ForexBuying     string `xml:"ForexBuying"`
	ForexSelling    string `xml:"ForexSelling"`
	BanknoteBuying  string `xml:"BanknoteBuying"`
	BanknoteSelling string `xml:"BanknoteSelling"`
}

// Parse decodes a bulletin XML document (today.xml or an archive file).
func Parse(data []byte) (*Bulletin, error) {
	var x xmlBulletin
	if err := xml.Unmarshal(data, &x); err != nil {
		return nil, fmt.Errorf("tcmb: decode xml: %w", err)
	}
	// "Date" is MM/DD/YYYY; "Tarih" is DD.MM.YYYY. Prefer the unambiguous Turkish one.
	date, err := time.Parse("02.01.2006", x.Tarih)
	if err != nil {
		if date, err = time.Parse("01/02/2006", x.Date); err != nil {
			return nil, fmt.Errorf("tcmb: bulletin has no valid date (Tarih=%q)", x.Tarih)
		}
	}
	b := &Bulletin{Date: date, Number: x.BultenNo}
	for _, c := range x.Currencies {
		r := Rate{
			Code:   strings.TrimSpace(c.Code),
			NameTR: strings.TrimSpace(c.Isim),
			NameEN: strings.TrimSpace(c.CurrencyName),
		}
		if r.Unit, err = strconv.Atoi(strings.TrimSpace(c.Unit)); err != nil || r.Unit <= 0 {
			return nil, fmt.Errorf("tcmb: %s has invalid unit %q", r.Code, c.Unit)
		}
		for _, f := range []struct {
			raw string
			dst **Decimal
		}{
			{c.ForexBuying, &r.ForexBuying},
			{c.ForexSelling, &r.ForexSelling},
			{c.BanknoteBuying, &r.BanknoteBuying},
			{c.BanknoteSelling, &r.BanknoteSelling},
		} {
			if strings.TrimSpace(f.raw) == "" {
				continue
			}
			d, err := ParseDecimal(f.raw)
			if err != nil {
				return nil, fmt.Errorf("tcmb: %s: %w", r.Code, err)
			}
			*f.dst = &d
		}
		b.Rates = append(b.Rates, r)
	}
	if len(b.Rates) == 0 {
		return nil, fmt.Errorf("tcmb: bulletin %s contains no currencies", b.Day())
	}
	sort.SliceStable(b.Rates, func(i, j int) bool { return priority(b.Rates[i].Code) < priority(b.Rates[j].Code) })
	return b, nil
}

var order = map[string]int{"USD": 0, "EUR": 1, "GBP": 2, "CHF": 3}

// priority keeps the most used currencies first; the rest keep TCMB's order.
func priority(code string) int {
	if p, ok := order[code]; ok {
		return p
	}
	return len(order)
}
