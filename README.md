# StokKasir

A point-of-sale and inventory app for small Indonesian shops (UMKM): a fast cashier screen with barcode scanning, stock that is updated by every sale, and daily revenue and gross-profit reports for the owner.

**Stack:** Go · PostgreSQL · React · TypeScript · Tailwind CSS · Playwright · Docker · GitHub Actions

> **Live demo:** _add your Vercel URL here after deploying_ · owner `pemilik@stokkasir.test` / cashier `kasir@stokkasir.test`, password `demo12345` (one-click buttons on the sign-in page)

The interface is in Indonesian, the language of its users. The code and documentation are in English.

![Cashier screen](docs/screenshots/03-pos.png)

## Features

**Cashier (Kasir)**
- Scan a barcode or type a name/SKU and press Enter; scanning the same item twice adds to the quantity.
- Category filters, product cards with live stock, sold-out items disabled, quantity capped at the stock.
- Discount, cash / QRIS / bank transfer, quick cash buttons (exact, next banknotes) and automatic change.
- Printable receipt sized for 58/80 mm thermal printers, with a per-day number like `TRX-20261221-0014`.
- Works on a phone: the cart becomes a bottom sheet.

**Owner (Pemilik)**
- Dashboard: revenue, transactions, gross profit and average sale versus the previous period, a daily revenue chart (with a table view), best sellers, payment-method split and items to restock.
- Products with SKU, barcode, category, unit, cost and sell price, margin, minimum stock.
- Stock ledger: goods received (updates the cost price), corrections with a required reason, and every sale and void. Stock can only change through this ledger, so every unit is accounted for.
- Sales history with date, cashier and status filters; voiding a sale (owner only, with a reason) returns its items to stock.
- User management: create cashiers, deactivate them (they are signed out immediately).

| Dashboard | Receipt |
|---|---|
| ![Dashboard](docs/screenshots/02-dashboard.png) | ![Receipt](docs/screenshots/04-receipt.png) |
| **Stock ledger** | **Phone** |
| ![Stock ledger](docs/screenshots/06-stock-ledger.png) | ![Phone](docs/screenshots/07-mobile-pos.png) |

## How a sale is kept correct

The checkout is the part of a POS that must never be wrong, so it is handled entirely by the server in one database transaction:

1. The browser sends only product ids and quantities. **Prices and costs are read from the database**; a request that includes a price is rejected.
2. The product rows are locked with `SELECT … FOR UPDATE` **in id order**, so two cashiers selling the same items wait for each other instead of deadlocking.
3. If any item is short, the whole sale is refused with `409 insufficient_stock` and the amounts left; the cashier screen adjusts the cart and explains why.
4. The sale, its lines (with the name and price at the time of sale), the stock decrease and the ledger entries are written together. A `CHECK (stock >= 0)` constraint is the last line of defence.
5. The receipt number comes from a per-day counter row (`INSERT … ON CONFLICT DO UPDATE … RETURNING`), so numbers are unique and gap-free per day in the shop's timezone (`Asia/Jakarta`).

An integration test fires **30 simultaneous checkouts at 10 units of stock** and checks that exactly 10 succeed, stock ends at 0, receipt numbers are unique and the ledger adds up.

## Testing

| Layer | Tool | What it covers |
|---|---|---|
| Unit | Go `testing` | Totals, change, discount and cash rules, cart merging, product/stock validation, JWT, bcrypt |
| API integration | Go `testing` + real PostgreSQL | Roles and permissions, checkout, oversell under concurrency, void, stock ledger, reports, CORS |
| API contract | Postman collection ([docs/](docs/StokKasir.postman_collection.json)) | 19 requests, 21 assertions incl. negative cases (401/403/409/422) |
| End-to-end | Playwright (TypeScript) | Sign in and role redirects, scan-to-sale with change and receipt, stock limits, QRIS + void, product form validation, stock in/adjust, phone smoke tests |
| CI | GitHub Actions | gofmt, vet, all Go tests with `-race`, type check and build, Playwright, Newman |

See the [test plan](docs/TEST_PLAN.md) for scope, cases and the bugs the tests caught during development.

## Architecture

```
frontend/  React + TypeScript (Vite)  ──HTTP/JSON──▶  backend/  Go REST API  ──▶  PostgreSQL
           TanStack Query, React Router               chi router, pgx, JWT
```

```
backend/
  cmd/api/            entry point: config, migrations, seed, HTTP server
  internal/domain/    business rules: totals, change, validation (no DB or HTTP code)
  internal/store/     all SQL: products, stock ledger, checkout, void, reports
  internal/api/       HTTP handlers, auth and role middleware, JSON errors
  internal/auth/      JWT and bcrypt
  internal/db/        connection + embedded SQL migrations
  internal/seed/      demo shop: 24 products, two weeks of sales
frontend/
  src/pages/          Kasir (POS), Dashboard, Produk, Stok, Transaksi, Pengguna, Login
  src/components/     UI kit, layout, receipt, revenue chart
  src/lib/            typed API client, auth context, Rupiah/date formatting
  e2e/                Playwright tests
docs/                 Postman collection, test plan, screenshots
```

Money is stored as whole Rupiah in `BIGINT` columns (no floating point). Report dates use the shop's timezone in SQL (`created_at AT TIME ZONE 'Asia/Jakarta'`), so a sale at 23:30 WIB counts for that day, not the next.

## Run it locally

Requirements: Docker Desktop and Node.js 20+. Go is optional (the API runs in Docker).

```bash
# 1. Database + API (creates the demo shop on first start)
docker compose up --build -d

# 2. Frontend
cd frontend
npm install
npm run dev
```

Open http://localhost:5174 and click **Masuk sebagai Pemilik** or **Masuk sebagai Kasir**.

### Run the tests

```bash
# Go unit + integration tests (uses the stokkasir_test database from docker compose)
cd backend
TEST_DATABASE_URL="postgres://stokkasir:stokkasir@localhost:5434/stokkasir_test?sslmode=disable" go test -race ./...

# Playwright (needs the API running)
cd frontend
npx playwright install chromium   # or set PW_CHANNEL=msedge to use the installed Edge
npm run test:e2e

# Postman collection from the command line
npx newman run docs/StokKasir.postman_collection.json
```

No Go installed? Run the backend checks inside Docker:

```bash
docker run --rm -v "$PWD/backend:/src" -w /src golang:1.25 sh scripts/docker-go.sh check
```

## API

All endpoints are under `/api` and return JSON. Errors always look like
`{"error": {"code": "validation_failed", "message": "...", "fields": {"sku": "..."}}}`; a stock shortage adds `"items": [{"product_id", "name", "requested", "available"}]`.

| Method | Path | Who | Description |
|---|---|---|---|
| GET | `/health` | public | API and database status |
| POST | `/auth/login` | public | JWT token and user |
| GET | `/auth/me` | all | Current user |
| GET / POST / PATCH | `/users`, `/users/{id}` | owner | List, create, activate/deactivate |
| GET / POST | `/categories` | all / owner | List with product counts, create |
| GET | `/products?q=&barcode=&category_id=&low_stock=1&active=&sort=&page=` | all | Cashiers see active products without cost price |
| POST / PUT | `/products`, `/products/{id}` | owner | Create, update (stock is not writable here) |
| GET / POST | `/stock/movements?product_id=&type=` | owner | Ledger; record goods received or a correction |
| POST | `/sales` | all | Checkout |
| GET | `/sales?from=&to=&status=&cashier_id=&q=&page=`, `/sales/{id}` | all | Cashiers only see their own sales |
| POST | `/sales/{id}/void` | owner | Cancel with a reason, returns stock |
| GET | `/reports/summary?from=&to=` | owner | Revenue, profit, daily series, top products, payment split, low stock |

## Deploy (free tiers)

1. **Database**: create a PostgreSQL database on [Neon](https://neon.tech) or Supabase and copy the connection string.
2. **API**: on [Render](https://render.com), create a *Web Service* from this repo with root directory `backend` and the Docker runtime. Set the variables from [`backend/.env.example`](backend/.env.example) (`APP_ENV=production`, `DATABASE_URL`, a random `JWT_SECRET` of 32+ characters, `CORS_ORIGINS` = your Vercel URL). For a public demo also set `SEED_DEMO=true` and `DEMO_RESET_DAILY=true`: the database is **erased** and seeded again on the first start of each day, so visitors always find clean data.
3. **Frontend**: on [Vercel](https://vercel.com), import the repo with root directory `frontend` and set `VITE_API_URL` to the Render URL.
4. Put the Vercel URL at the top of this README and on your portfolio.
5. Optional: set the GitHub Actions variable `DEMO_API_URL` to the Render URL. [`demo-warmup.yml`](.github/workflows/demo-warmup.yml) then wakes the API once after midnight (WIB), so the daily reset is done before anyone visits.

Free Render services sleep after 15 quiet minutes. The first visit then takes about a minute, and the frontend says so while it waits.

## What I learned / decisions

- Stock is never a field you can edit: it only changes through ledger entries written in the same transaction as the sale, so "why is the stock 43?" always has an answer.
- Copying the product name and price onto each sale line keeps old receipts correct after prices change.
- Locking rows in a fixed order is what makes concurrent checkouts safe without deadlocks; the concurrency test proves it.
- Testing caught real issues: the sign-in page ignored the page the user came from, a barcode scanned before the product list loaded was reported as "not found", form errors stayed after the field was fixed, and the cashier screen only loaded the first 100 products.
