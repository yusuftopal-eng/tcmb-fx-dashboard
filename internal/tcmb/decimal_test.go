package tcmb

import (
	"encoding/json"
	"testing"
)

func TestParseDecimal(t *testing.T) {
	cases := map[string]Decimal{
		"50.6955": 50_695_500, "0.03770": 37_700, "1335": 1_335_000_000, " 1.5 ": 1_500_000, "-2.25": -2_250_000,
	}
	for in, want := range cases {
		got, err := ParseDecimal(in)
		if err != nil || got != want {
			t.Errorf("ParseDecimal(%q) = %v, %v; want %v", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "abc", "1,5", "1.2345678", ".5", "1.-5", "1e3"} {
		if _, err := ParseDecimal(bad); err == nil {
			t.Errorf("ParseDecimal(%q) should fail", bad)
		}
	}
}

func TestDecimalStringAndJSON(t *testing.T) {
	for in, want := range map[string]string{"50.6955": "50.6955", "1335": "1335.00", "0.0377": "0.0377", "-2.5": "-2.50"} {
		if got := MustDecimal(in).String(); got != want {
			t.Errorf("%s → %s, want %s", in, got, want)
		}
	}
	b, _ := json.Marshal(struct{ V Decimal }{MustDecimal("0.03820")})
	if string(b) != `{"V":0.0382}` {
		t.Fatalf("json = %s", b)
	}
	var back struct{ V Decimal }
	if err := json.Unmarshal(b, &back); err != nil || back.V != MustDecimal("0.0382") {
		t.Fatalf("round trip: %v %v", back.V, err)
	}
}
