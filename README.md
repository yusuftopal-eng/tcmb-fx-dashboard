# TCMB FX Dashboard

[![CI](https://github.com/yusuftopal-eng/tcmb-fx-dashboard/actions/workflows/ci.yml/badge.svg)](https://github.com/yusuftopal-eng/tcmb-fx-dashboard/actions/workflows/ci.yml)
![Go 1.24](https://img.shields.io/badge/Go-1.24-00ADD8)
![Dependencies](https://img.shields.io/badge/dependencies-0-brightgreen)
![License](https://img.shields.io/badge/license-MIT-green)

A small Go service that keeps the **Central Bank of the Republic of Türkiye (TCMB)** exchange rate bulletins in sync,
serves them through a JSON API, and ships a dashboard with history charts and a currency converter — as a single
7 MB static binary with **zero third-party dependencies**.

![Dashboard](docs/dashboard-light.png)

<details><summary>Dark mode</summary>

![Dashboard in dark mode](docs/dashboard-dark.png)
</details>

## Features

- **Sync**: backfills the last 400 days on start, then checks every 15 minutes. Weekends are skipped without a request; past days without a bulletin (public holidays) are remembered; today is retried until TCMB publishes (~15:30 Türkiye time).
- **Resilient fetching**: timeouts, retries with exponential backoff on network errors and 5xx, bounded worker pool, graceful shutdown.
- **Exact arithmetic**: rates are fixed-point integers (6 decimals); conversions use `math/big.Rat` and round once at the end. Units are respected (JPY is quoted per 100 yen).
- **Storage**: one JSON file per day, written atomically (temp file + rename) — bulletins never change, so no database is needed.
- **API** with input validation and consistent JSON errors; **dashboard** embedded in the binary (vanilla JS, hand-drawn SVG chart with hover, light/dark, mobile layout).

## API

| Endpoint | Description |
|---|---|
| `GET /api/latest` | Latest bulletin with each currency's change vs. the previous bulletin |
| `GET /api/bulletins/{YYYY-MM-DD}` | A specific day (`404` for weekends/holidays) |
| `GET /api/series/{code}?days=90&side=forexSelling` | Time series with min/max/change summary |
| `GET /api/convert?from=USD&to=EUR&amount=100&side=forexSelling` | Conversion through TRY |
| `GET /healthz` | Status, number of stored bulletins, latest date |

`side` is one of `forexBuying`, `forexSelling` (default), `banknoteBuying`, `banknoteSelling`.

```console
$ curl -s 'localhost:8080/api/convert?from=USD&to=EUR&amount=100'
{"amount":100.00,"date":"2026-11-27","from":"USD","result":91.1694,"side":"forexSelling","to":"EUR"}
```

## Running

```bash
go run ./cmd/fxd                  # live data from tcmb.gov.tr → http://localhost:8080
make demo                         # offline: real TCMB USD/EUR/GBP history from testdata/history.csv
docker compose up --build         # scratch-based image, data in a named volume
```

| Flag / env | Default | |
|---|---|---|
| `-addr` / `FXD_ADDR` | `:8080` | listen address |
| `-data` / `FXD_DATA` | `data` | bulletin directory |
| `-source` / `FXD_SOURCE` | `tcmb` | `tcmb`, `dir:<path>` (XML files) or `csv:<file>` |
| `-days` | `400` | history kept in sync |
| `-interval` | `15m` | check interval |

## Design

```
cmd/fxd            flags, wiring, graceful shutdown
internal/tcmb      Decimal type, XML parser, HTTP/dir/CSV sources, Syncer (backfill + loop)
internal/store     file-per-day JSON store with in-memory index
internal/fx        conversion, series, summaries (pure functions)
internal/server    net/http handlers (Go 1.22+ routing patterns), logging and recovery middleware
web/static         dashboard (embedded with go:embed)
testdata           a real TCMB bulletin (27 Nov 2026) and USD/EUR/GBP history
```

Notes on TCMB's data:

- The XML has empty elements (`<BanknoteBuying></BanknoteBuying>`) and self-closing ones (`<ForexSelling/>`) for rates that are not published; both become `null`, never `0`.
- Names are padded with spaces (`ÖZEL ÇEKME HAKKI (SDR)          `) and some currencies are quoted per 100 units.
- Archive files live at `/kurlar/YYYYMM/DDMMYYYY.xml` and return `404` on weekends and holidays.
- Days are computed in `Europe/Istanbul`; zone data is embedded (`time/tzdata`) so the scratch image needs no OS files.

## Development

```bash
make test    # go test -race (18 tests: parser, decimal, HTTP retries, sync, store, fx, handlers)
make lint    # gofmt + go vet
make cover
```

## Disclaimer

Rates are TCMB's indicative rates for information only; banks apply their own rates. Not investment advice.
This project is not affiliated with TCMB.

---

## Türkçe özet

TCMB'nin günlük döviz kuru bültenlerini otomatik indiren, JSON API olarak sunan ve geçmiş grafiği ile döviz çeviricisi içeren
bir panel. Go ile yazıldı, hiçbir harici kütüphane kullanmıyor ve tek bir 7 MB dosya olarak çalışıyor. Hafta sonu ve resmî
tatilleri tanır, ağ hatalarında yeniden dener, kurları kayan nokta yerine tam sayı olarak saklar (yuvarlama hatası olmaz).
Çalıştırmak için: `go run ./cmd/fxd` → `http://localhost:8080`. İnternetsiz demo: `make demo`.

## License

MIT
