package server

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/yusuftopal-eng/tcmb-fx-dashboard/internal/store"
	"github.com/yusuftopal-eng/tcmb-fx-dashboard/internal/tcmb"
)

func newServer(t *testing.T, withData bool) http.Handler {
	t.Helper()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if withData {
		data, _ := os.ReadFile("../../testdata/today.xml")
		today, err := tcmb.Parse(data)
		if err != nil {
			t.Fatal(err)
		}
		prev := *today
		prev.Date = today.Date.AddDate(0, 0, -1)
		usd := tcmb.MustDecimal("50.6777")
		prev.Rates = []tcmb.Rate{{Code: "USD", Unit: 1, ForexSelling: &usd}}
		for _, b := range []*tcmb.Bulletin{&prev, today} {
			if err := st.Put(b); err != nil {
				t.Fatal(err)
			}
		}
	}
	static := fstest.MapFS{"index.html": {Data: []byte("<h1>dashboard</h1>")}}
	return (&Server{Store: st, Static: static, Version: "test", Log: slog.New(slog.NewTextHandler(io.Discard, nil))}).Handler()
}

func get(t *testing.T, h http.Handler, path string) (int, map[string]any) {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	var body map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	return rec.Code, body
}

func TestLatestWithChange(t *testing.T) {
	code, body := get(t, newServer(t, true), "/api/latest")
	if code != 200 || body["date"] != "2026-11-27" || body["previousDate"] != "2026-11-26" {
		t.Fatalf("%d %v", code, body)
	}
	usd := body["rates"].([]any)[0].(map[string]any)
	if usd["code"] != "USD" || usd["changePercent"] != 0.04 || usd["forexSelling"] != 50.6955 {
		t.Fatalf("usd = %v", usd)
	}
	eur := body["rates"].([]any)[1].(map[string]any)
	if eur["changePercent"] != nil {
		t.Fatal("no previous EUR rate → change must be null")
	}
}

func TestEndpoints(t *testing.T) {
	h := newServer(t, true)
	cases := []struct {
		path string
		code int
		has  string
	}{
		{"/healthz", 200, `"bulletins":2`},
		{"/api/bulletins/2026-11-27", 200, `"number":"2026/224"`},
		{"/api/bulletins/2026-11-28", 404, "weekend"},
		{"/api/bulletins/yesterday", 400, "YYYY-MM-DD"},
		{"/api/series/usd?days=30", 200, `"changePercent":0.04`},
		{"/api/series/USD?days=0", 400, "days"},
		{"/api/series/USD?side=mid", 400, "unknown side"},
		{"/api/series/XYZ", 404, "unknown currency"},
		{"/api/convert?from=usd&to=eur&amount=100", 200, `"result":91.1694`},
		{"/api/convert?from=USD&to=TRY&amount=1,5", 200, `"result":76.0433`},
		{"/api/convert?from=USD&to=TRY&amount=-1", 400, "positive"},
		{"/api/convert?from=USD&amount=1", 400, "required"},
		{"/api/convert?from=RON&to=TRY&amount=1&side=banknoteSelling", 422, "not published"},
		{"/", 200, "dashboard"},
	}
	for _, c := range cases {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, c.path, nil))
		if rec.Code != c.code || !strings.Contains(rec.Body.String(), c.has) {
			t.Errorf("GET %s = %d %s; want %d containing %q", c.path, rec.Code, rec.Body.String(), c.code, c.has)
		}
	}
}

func TestEmptyStoreAndMethods(t *testing.T) {
	h := newServer(t, false)
	if code, body := get(t, h, "/api/latest"); code != 503 || !strings.Contains(body["error"].(string), "no bulletins") {
		t.Fatalf("%d %v", code, body)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/latest", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST = %d", rec.Code)
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("security header missing")
	}
}
