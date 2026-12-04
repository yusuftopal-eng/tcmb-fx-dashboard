package tcmb

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
	"time"
)

func testSource(url string) *HTTPSource {
	return &HTTPSource{BaseURL: url, Client: &http.Client{Timeout: time.Second}, Retries: 2, Backoff: time.Millisecond}
}

func TestHTTPSource(t *testing.T) {
	fixture, _ := os.ReadFile("../../testdata/today.xml")
	var flaky atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/202611/27112026.xml", "/today.xml":
			if r.Header.Get("User-Agent") == "" {
				t.Error("missing User-Agent")
			}
			w.Write(fixture)
		case "/202611/25112026.xml": // fails twice, then works
			if flaky.Add(1) <= 2 {
				http.Error(w, "busy", http.StatusServiceUnavailable)
				return
			}
			w.Write(fixture)
		case "/202611/24112026.xml":
			http.Error(w, "forbidden", http.StatusForbidden)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	src := testSource(srv.URL)
	ctx := context.Background()
	day := func(d int) time.Time { return time.Date(2026, 11, d, 0, 0, 0, 0, time.UTC) }

	if b, err := src.Fetch(ctx, day(27)); err != nil || b.Day() != "2026-11-27" {
		t.Fatalf("fetch: %v %v", b, err)
	}
	if b, err := src.Latest(ctx); err != nil || len(b.Rates) == 0 {
		t.Fatalf("latest: %v", err)
	}
	if _, err := src.Fetch(ctx, day(28)); !errors.Is(err, ErrNoBulletin) {
		t.Fatalf("weekend should be ErrNoBulletin, got %v", err)
	}
	if _, err := src.Fetch(ctx, day(25)); err != nil || flaky.Load() != 3 {
		t.Fatalf("retry: err=%v attempts=%d", err, flaky.Load())
	}
	if _, err := src.Fetch(ctx, day(24)); err == nil || errors.Is(err, ErrNoBulletin) {
		t.Fatalf("403 must be a plain error, got %v", err)
	}
}

func TestHTTPSourceGivesUpAfterRetries(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer srv.Close()
	if _, err := testSource(srv.URL).Latest(context.Background()); err == nil || calls.Load() != 3 {
		t.Fatalf("err=%v calls=%d", err, calls.Load())
	}
}

func TestDirAndCSVSources(t *testing.T) {
	dir := t.TempDir()
	fixture, _ := os.ReadFile("../../testdata/today.xml")
	os.WriteFile(dir+"/2026-11-27.xml", fixture, 0o644)
	ctx := context.Background()
	if _, err := (DirSource{Dir: dir}).Fetch(ctx, time.Date(2026, 11, 27, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	if _, err := (DirSource{Dir: dir}).Fetch(ctx, time.Date(2026, 11, 26, 0, 0, 0, 0, time.UTC)); !errors.Is(err, ErrNoBulletin) {
		t.Fatal(err)
	}
	csvSrc, err := LoadCSV("../../testdata/history.csv")
	if err != nil {
		t.Fatal(err)
	}
	b, err := csvSrc.Fetch(ctx, time.Date(2026, 11, 26, 0, 0, 0, 0, time.UTC))
	if err != nil || len(b.Rates) != 3 {
		t.Fatalf("csv: %v %v", b, err)
	}
	if eur, _ := b.Rate("EUR"); *eur.ForexSelling != MustDecimal("55.5968") {
		t.Fatalf("EUR = %v", eur.ForexSelling)
	}
}
