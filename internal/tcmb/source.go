package tcmb

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

// ErrNoBulletin means no bulletin exists for that day: weekends, public holidays, or not published yet.
var ErrNoBulletin = errors.New("tcmb: no bulletin for this date")

// Source returns the bulletin for a calendar day.
type Source interface {
	Fetch(ctx context.Context, day time.Time) (*Bulletin, error)
}

// HTTPSource downloads bulletins from tcmb.gov.tr.
type HTTPSource struct {
	BaseURL string // default https://www.tcmb.gov.tr/kurlar
	Client  *http.Client
	Retries int           // extra attempts on network errors and 5xx
	Backoff time.Duration // base delay, doubled per attempt
}

// NewHTTPSource returns a source with sensible timeouts and retries.
func NewHTTPSource() *HTTPSource {
	return &HTTPSource{
		BaseURL: "https://www.tcmb.gov.tr/kurlar",
		Client:  &http.Client{Timeout: 15 * time.Second},
		Retries: 2,
		Backoff: 500 * time.Millisecond,
	}
}

// ArchivePath is TCMB's path for a given day: 202611/27112026.xml.
func ArchivePath(day time.Time) string {
	return day.Format("200601") + "/" + day.Format("02012006") + ".xml"
}

// Fetch downloads the archive file for day.
func (s *HTTPSource) Fetch(ctx context.Context, day time.Time) (*Bulletin, error) {
	return s.get(ctx, s.BaseURL+"/"+ArchivePath(day))
}

// Latest downloads today.xml, the most recently published bulletin.
func (s *HTTPSource) Latest(ctx context.Context) (*Bulletin, error) {
	return s.get(ctx, s.BaseURL+"/today.xml")
}

type retryableError struct{ error }

func (s *HTTPSource) get(ctx context.Context, url string) (*Bulletin, error) {
	var lastErr error
	for attempt := 0; attempt <= s.Retries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(s.Backoff << (attempt - 1)):
			}
		}
		b, err := s.once(ctx, url)
		var retry retryableError
		if err == nil || !errors.As(err, &retry) {
			return b, err
		}
		lastErr = retry.error
	}
	return nil, lastErr
}

func (s *HTTPSource) once(ctx context.Context, url string) (*Bulletin, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "tcmb-fx-dashboard/1.0 (+https://github.com/yusuftopal-eng/tcmb-fx-dashboard)")
	res, err := s.Client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, retryableError{fmt.Errorf("tcmb: request %s: %w", url, err)}
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusNotFound:
		return nil, ErrNoBulletin
	case res.StatusCode >= 500:
		return nil, retryableError{fmt.Errorf("tcmb: %s returned %s", url, res.Status)}
	case res.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("tcmb: %s returned %s", url, res.Status)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return nil, retryableError{fmt.Errorf("tcmb: read body: %w", err)}
	}
	return Parse(data)
}

// DirSource reads YYYY-MM-DD.xml files from a directory; used for the offline demo and tests.
type DirSource struct{ Dir string }

// Fetch reads the file for day, or returns ErrNoBulletin when it does not exist.
func (s DirSource) Fetch(_ context.Context, day time.Time) (*Bulletin, error) {
	data, err := os.ReadFile(filepath.Join(s.Dir, day.Format(time.DateOnly)+".xml"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrNoBulletin
	}
	if err != nil {
		return nil, err
	}
	return Parse(data)
}
