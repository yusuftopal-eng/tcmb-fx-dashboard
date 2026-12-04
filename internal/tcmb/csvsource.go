package tcmb

import (
	"context"
	"encoding/csv"
	"fmt"
	"os"
	"strconv"
	"time"
)

// CSVSource serves bulletins from a CSV file with the columns date,code,unit,forex_buying,forex_selling.
// It powers the offline demo (testdata/history.csv holds real TCMB rates for USD, EUR and GBP).
type CSVSource struct {
	days map[string]*Bulletin
}

// LoadCSV reads the whole file.
func LoadCSV(path string) (*CSVSource, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	records, err := csv.NewReader(f).ReadAll()
	if err != nil {
		return nil, fmt.Errorf("csv source: %w", err)
	}
	s := &CSVSource{days: map[string]*Bulletin{}}
	for i, rec := range records {
		if i == 0 || len(rec) != 5 {
			continue
		}
		day, err := time.Parse(time.DateOnly, rec[0])
		if err != nil {
			return nil, fmt.Errorf("csv source line %d: %w", i+1, err)
		}
		unit, err := strconv.Atoi(rec[2])
		if err != nil {
			return nil, fmt.Errorf("csv source line %d: %w", i+1, err)
		}
		buy, err1 := ParseDecimal(rec[3])
		sell, err2 := ParseDecimal(rec[4])
		if err1 != nil || err2 != nil {
			return nil, fmt.Errorf("csv source line %d: invalid rate", i+1)
		}
		b := s.days[rec[0]]
		if b == nil {
			b = &Bulletin{Date: day, Number: "csv"}
			s.days[rec[0]] = b
		}
		b.Rates = append(b.Rates, Rate{Code: rec[1], Unit: unit, NameTR: names[rec[1]], NameEN: rec[1], ForexBuying: &buy, ForexSelling: &sell})
	}
	return s, nil
}

var names = map[string]string{"USD": "ABD DOLARI", "EUR": "EURO", "GBP": "İNGİLİZ STERLİNİ"}

// Fetch returns the bulletin for day or ErrNoBulletin.
func (s *CSVSource) Fetch(_ context.Context, day time.Time) (*Bulletin, error) {
	if b, ok := s.days[day.Format(time.DateOnly)]; ok {
		return b, nil
	}
	return nil, ErrNoBulletin
}
