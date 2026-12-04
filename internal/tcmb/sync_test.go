package tcmb

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"
)

type fakeSource struct {
	mu    sync.Mutex
	calls map[string]int
	fail  map[string]bool
}

func (f *fakeSource) Fetch(_ context.Context, day time.Time) (*Bulletin, error) {
	key := day.Format(time.DateOnly)
	f.mu.Lock()
	f.calls[key]++
	f.mu.Unlock()
	switch {
	case f.fail[key]:
		return nil, errors.New("boom")
	case key == "2026-10-29" || key == "2026-11-27": // Republic Day; today before 15:30
		return nil, ErrNoBulletin
	}
	return &Bulletin{Date: day, Rates: []Rate{{Code: "USD", Unit: 1}}}, nil
}

type memRepo struct {
	mu      sync.Mutex
	days    map[string]*Bulletin
	missing map[string]bool
}

func (r *memRepo) Known(day time.Time) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	k := day.Format(time.DateOnly)
	return r.days[k] != nil || r.missing[k]
}
func (r *memRepo) Put(b *Bulletin) error {
	r.mu.Lock()
	r.days[b.Day()] = b
	r.mu.Unlock()
	return nil
}
func (r *memRepo) MarkMissing(day time.Time) error {
	r.mu.Lock()
	r.missing[day.Format(time.DateOnly)] = true
	r.mu.Unlock()
	return nil
}

func TestBackfill(t *testing.T) {
	src := &fakeSource{calls: map[string]int{}, fail: map[string]bool{"2026-11-02": true}}
	repo := &memRepo{days: map[string]*Bulletin{}, missing: map[string]bool{}}
	// Friday 27 Nov 2026, 10:00 in Istanbul: today's bulletin is not out yet.
	now := time.Date(2026, 11, 27, 7, 0, 0, 0, time.UTC)
	s := &Syncer{Source: src, Repo: repo, Concurrency: 3, Now: func() time.Time { return now }, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}

	res := s.Backfill(context.Background(), 30)
	// 28 Oct – 27 Nov holds 23 business days: 20 fetched, 29 Oct (holiday) and today missing, 2 Nov failed.
	if res.Fetched != 20 || res.Missing != 2 || res.Failed != 1 {
		t.Fatalf("first run = %+v", res)
	}
	for day := range src.calls {
		d, _ := time.Parse(time.DateOnly, day)
		if IsWeekend(d) {
			t.Fatalf("weekend %s was requested", day)
		}
	}
	if !repo.missing["2026-10-29"] || repo.missing["2026-11-27"] {
		t.Fatal("past holiday must be remembered; today must not")
	}

	// Second run: only the failed day and today are tried again.
	delete(src.fail, "2026-11-02")
	res = s.Backfill(context.Background(), 30)
	if res.Fetched != 1 || res.Missing != 1 || src.calls["2026-10-29"] != 1 || src.calls["2026-11-27"] != 2 {
		t.Fatalf("second run = %+v calls=%v", res, src.calls)
	}
}

func TestDayUsesTurkeyTime(t *testing.T) {
	// 22:30 UTC on 26 Nov is already 27 Nov in Istanbul (UTC+3).
	if got := Day(time.Date(2026, 11, 26, 22, 30, 0, 0, time.UTC)).Format(time.DateOnly); got != "2026-11-27" {
		t.Fatal(got)
	}
}
