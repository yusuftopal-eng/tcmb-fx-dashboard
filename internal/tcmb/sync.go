package tcmb

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"
	_ "time/tzdata" // embed zone data so the binary works in scratch containers
)

// Istanbul is Türkiye's time zone; TCMB publishes around 15:30 local time on business days.
var Istanbul = mustLoad("Europe/Istanbul")

func mustLoad(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return loc
}

// Repository is what the syncer needs from storage.
type Repository interface {
	Known(day time.Time) bool
	Put(b *Bulletin) error
	MarkMissing(day time.Time) error
}

// Syncer fills the repository with bulletins.
type Syncer struct {
	Source      Source
	Repo        Repository
	Concurrency int
	Log         *slog.Logger
	Now         func() time.Time
}

// Day truncates t to the calendar day in Türkiye, expressed as 00:00 UTC (the convention used by Bulletin.Date).
func Day(t time.Time) time.Time {
	y, m, d := t.In(Istanbul).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// IsWeekend reports whether day is a Saturday or Sunday; TCMB never publishes then.
func IsWeekend(day time.Time) bool {
	wd := day.Weekday()
	return wd == time.Saturday || wd == time.Sunday
}

// Result summarises a sync run.
type Result struct {
	Fetched, Missing, Failed int
}

// Backfill fetches every business day in the last `days` days that is not stored yet.
// Past days without a bulletin (public holidays) are remembered; today is retried on the next run,
// because its bulletin may simply not be published yet.
func (s *Syncer) Backfill(ctx context.Context, days int) Result {
	today := Day(s.now())
	var todo []time.Time
	for i := days; i >= 0; i-- {
		day := today.AddDate(0, 0, -i)
		if !IsWeekend(day) && !s.Repo.Known(day) {
			todo = append(todo, day)
		}
	}

	var (
		mu  sync.Mutex
		res Result
		wg  sync.WaitGroup
	)
	jobs := make(chan time.Time)
	workers := max(1, s.Concurrency)
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for day := range jobs {
				outcome := s.one(ctx, day, day.Before(today))
				mu.Lock()
				switch outcome {
				case fetched:
					res.Fetched++
				case missing:
					res.Missing++
				case failed:
					res.Failed++
				}
				mu.Unlock()
			}
		}()
	}
	for _, d := range todo {
		select {
		case jobs <- d:
		case <-ctx.Done():
		}
	}
	close(jobs)
	wg.Wait()
	return res
}

type outcome int

const (
	fetched outcome = iota
	missing
	failed
)

func (s *Syncer) one(ctx context.Context, day time.Time, past bool) outcome {
	b, err := s.Source.Fetch(ctx, day)
	switch {
	case errors.Is(err, ErrNoBulletin):
		if past {
			if err := s.Repo.MarkMissing(day); err != nil {
				s.log().Warn("mark missing", "day", day.Format(time.DateOnly), "err", err)
			}
		}
		return missing
	case err != nil:
		s.log().Warn("fetch bulletin", "day", day.Format(time.DateOnly), "err", err)
		return failed
	}
	if err := s.Repo.Put(b); err != nil {
		s.log().Error("store bulletin", "day", b.Day(), "err", err)
		return failed
	}
	return fetched
}

// Run backfills once, then checks again every interval until ctx is cancelled.
// A short interval is cheap: stored days are skipped without any request.
func (s *Syncer) Run(ctx context.Context, days int, interval time.Duration) {
	for {
		res := s.Backfill(ctx, days)
		if res.Fetched+res.Failed > 0 {
			s.log().Info("sync", "fetched", res.Fetched, "missing", res.Missing, "failed", res.Failed)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(interval):
		}
	}
}

func (s *Syncer) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Syncer) log() *slog.Logger {
	if s.Log != nil {
		return s.Log
	}
	return slog.Default()
}
