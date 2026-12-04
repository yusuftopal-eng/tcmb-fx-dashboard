// Package server exposes the HTTP API and the embedded dashboard.
package server

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strconv"
	"strings"
	"time"

	"github.com/yusuftopal-eng/tcmb-fx-dashboard/internal/fx"
	"github.com/yusuftopal-eng/tcmb-fx-dashboard/internal/store"
	"github.com/yusuftopal-eng/tcmb-fx-dashboard/internal/tcmb"
)

// Server wires handlers to a store.
type Server struct {
	Store   *store.Store
	Static  fs.FS
	Log     *slog.Logger
	Version string
}

// Handler returns the full HTTP handler with middleware.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.health)
	mux.HandleFunc("GET /api/latest", s.latest)
	mux.HandleFunc("GET /api/bulletins/{date}", s.bulletin)
	mux.HandleFunc("GET /api/series/{code}", s.series)
	mux.HandleFunc("GET /api/convert", s.convert)
	if s.Static != nil {
		mux.Handle("GET /", http.FileServerFS(s.Static))
	}
	return s.recoverer(s.logRequests(mux))
}

type apiError struct {
	Error string `json:"error"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, status int, msg string) { writeJSON(w, status, apiError{msg}) }

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	latest, _, err := s.Store.Latest()
	body := map[string]any{"status": "ok", "version": s.Version, "bulletins": s.Store.Len()}
	if err == nil {
		body["latest"] = latest.Day()
	}
	writeJSON(w, http.StatusOK, body)
}

// rateView adds the change since the previous bulletin to a rate.
type rateView struct {
	tcmb.Rate
	ChangePercent *float64 `json:"changePercent"`
}

func (s *Server) latest(w http.ResponseWriter, _ *http.Request) {
	latest, prev, err := s.Store.Latest()
	if errors.Is(err, store.ErrEmpty) {
		fail(w, http.StatusServiceUnavailable, "no bulletins downloaded yet, try again shortly")
		return
	}
	rates := make([]rateView, 0, len(latest.Rates))
	for _, r := range latest.Rates {
		v := rateView{Rate: r}
		if prev != nil && r.ForexSelling != nil {
			if p, ok := prev.Rate(r.Code); ok && p.ForexSelling != nil && p.Unit == r.Unit {
				c := fx.PercentChange(*p.ForexSelling, *r.ForexSelling)
				v.ChangePercent = &c
			}
		}
		rates = append(rates, v)
	}
	body := map[string]any{"date": latest.Day(), "number": latest.Number, "rates": rates}
	if prev != nil {
		body["previousDate"] = prev.Day()
	}
	w.Header().Set("Cache-Control", "public, max-age=300")
	writeJSON(w, http.StatusOK, body)
}

func (s *Server) bulletin(w http.ResponseWriter, r *http.Request) {
	day, err := time.Parse(time.DateOnly, r.PathValue("date"))
	if err != nil {
		fail(w, http.StatusBadRequest, "date must be YYYY-MM-DD")
		return
	}
	b, ok := s.Store.Get(day)
	if !ok {
		fail(w, http.StatusNotFound, "no bulletin for "+day.Format(time.DateOnly)+" (weekend, holiday or not downloaded)")
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=86400, immutable")
	writeJSON(w, http.StatusOK, b)
}

func (s *Server) series(w http.ResponseWriter, r *http.Request) {
	code := strings.ToUpper(r.PathValue("code"))
	q := r.URL.Query()
	days := 90
	if v := q.Get("days"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 3660 {
			fail(w, http.StatusBadRequest, "days must be between 1 and 3660")
			return
		}
		days = n
	}
	side, err := fx.ParseSide(q.Get("side"))
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	latest, _, err := s.Store.Latest()
	if err != nil {
		fail(w, http.StatusServiceUnavailable, "no bulletins downloaded yet")
		return
	}
	if _, ok := latest.Rate(code); !ok {
		fail(w, http.StatusNotFound, "unknown currency "+code)
		return
	}
	points := fx.Series(s.Store.Range(fx.Since(latest.Date, days), latest.Date), code, side)
	r0, _ := latest.Rate(code)
	writeJSON(w, http.StatusOK, map[string]any{
		"code": code, "unit": r0.Unit, "side": side, "points": points, "summary": fx.Summarize(points),
	})
}

func (s *Server) convert(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	from, to := strings.ToUpper(q.Get("from")), strings.ToUpper(q.Get("to"))
	if from == "" || to == "" {
		fail(w, http.StatusBadRequest, "from and to are required")
		return
	}
	amount, err := tcmb.ParseDecimal(strings.ReplaceAll(q.Get("amount"), ",", "."))
	if err != nil || amount <= 0 {
		fail(w, http.StatusBadRequest, "amount must be a positive number")
		return
	}
	side, err := fx.ParseSide(q.Get("side"))
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	b, _, err := s.Store.Latest()
	if err != nil {
		fail(w, http.StatusServiceUnavailable, "no bulletins downloaded yet")
		return
	}
	result, err := fx.Convert(b, amount, from, to, side)
	switch {
	case errors.Is(err, fx.ErrUnknownCurrency), errors.Is(err, fx.ErrNoPrice):
		fail(w, http.StatusUnprocessableEntity, err.Error())
		return
	case err != nil:
		fail(w, http.StatusInternalServerError, "conversion failed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"from": from, "to": to, "amount": amount, "result": result, "side": side, "date": b.Day(),
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func (s *Server) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		next.ServeHTTP(rec, r)
		if strings.HasPrefix(r.URL.Path, "/api/") {
			s.logger().Info("http", "method", r.Method, "path", r.URL.Path, "status", rec.status, "ms", time.Since(start).Milliseconds())
		}
	})
}

func (s *Server) recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				s.logger().Error("panic", "err", v, "stack", string(debug.Stack()))
				fail(w, http.StatusInternalServerError, "internal error")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func (s *Server) logger() *slog.Logger {
	if s.Log != nil {
		return s.Log
	}
	return slog.Default()
}
