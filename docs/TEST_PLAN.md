# StokKasir test plan

## 1. Scope

| In scope | Out of scope |
|---|---|
| Sign in, roles (owner / cashier), deactivated users | Real payment gateways (QRIS and transfer are recorded, not processed) |
| Cashier screen: search, barcode, cart, discount, payment, change, receipt | Physical barcode scanners and thermal printers (simulated with keyboard input and print preview) |
| Checkout correctness: server prices, stock checks, concurrency | Load / performance testing beyond the concurrency test |
| Products, categories, stock ledger (in, adjust, sale, void) | Multi-store, offline mode (not built) |
| Sales history, void, reports | Cross-browser beyond Chromium/Edge |
| API validation, error format, permissions, CORS | |
| Responsive layout (desktop 1280px+, phone 390px) | |

**Main risks**, which get the most tests: selling stock that is not there, wrong totals or change, a cashier reaching owner-only data (cost prices, reports, void), and reports counting the wrong day.

## 2. Approach

| Level | Tool | Location | Runs in CI |
|---|---|---|---|
| Unit | Go `testing` | `backend/internal/**/*_test.go` | Yes |
| API integration (real PostgreSQL) | Go `httptest` | `backend/internal/api/api_test.go` | Yes |
| API contract / negative | Postman + Newman | `docs/StokKasir.postman_collection.json` | Yes |
| End-to-end UI | Playwright (TypeScript) | `frontend/e2e/` | Yes |
| Exploratory | Manual, desktop + phone | — | — |

E2E and Postman runs create their own uniquely named products, so they do not depend on the demo stock and can be repeated without resetting the database.

**Entry criteria:** API and database start cleanly, demo data is seeded.
**Exit criteria:** all automated tests pass, no open Critical/High defects.

## 3. Test cases

### Sign in and roles
| ID | Case | Expected | Automated |
|---|---|---|---|
| AUTH-01 | Wrong password | "Email atau kata sandi salah", stays on sign in | E2E, API, Postman |
| AUTH-02 | Owner signs in | Dashboard | E2E (desktop + phone), Postman |
| AUTH-03 | Cashier signs in | Cashier screen; menu shows only Kasir and Transaksi | E2E (desktop + phone) |
| AUTH-04 | Cashier opens `/`, `/produk`, `/stok`, `/pengguna` | Redirected to `/kasir` | E2E |
| AUTH-05 | Cashier calls owner-only endpoints | 403 | API, Postman |
| AUTH-06 | Signed out, open `/stok`, then sign in as owner | Returns to `/stok` | E2E |
| AUTH-07 | No token | 401 | API, Postman |
| AUTH-08 | Owner deactivates a cashier who is signed in | Cashier's next request is 401 | API |
| AUTH-09 | Owner deactivates their own account | Refused (422) | API |
| AUTH-10 | Public sign-up | Does not exist (404); only the owner creates users | API |

### Checkout
| ID | Case | Expected | Automated |
|---|---|---|---|
| POS-01 | Scan the same SKU twice | One line, quantity 2 | E2E, Unit |
| POS-02 | Cash below the total | "Uang kurang Rp …", Pay disabled; API 422 | E2E, API, Postman, Unit |
| POS-03 | Quick cash button, pay | Correct change, receipt with `TRX-YYYYMMDD-NNNN` | E2E, API, Postman |
| POS-04 | Stock goes down after a sale | 10 → 8 | E2E, API |
| POS-05 | Add more than the stock in the UI | Message "Stok … tinggal n", + disabled | E2E |
| POS-06 | Sold-out product | Card disabled, "Habis" | E2E |
| POS-07 | Request more than the stock from the API | 409 `insufficient_stock` with requested/available; nothing saved | API, Postman |
| POS-08 | **30 simultaneous checkouts for 10 units**, carts in mixed order | Exactly 10 succeed, stock 0, unique numbers, no deadlock | API (run 5× in a row) |
| POS-09 | Request includes a `unit_price` | 400; prices always come from the database | API |
| POS-10 | Discount above subtotal | 422 | API, Unit |
| POS-11 | QRIS / transfer | No cash needed, `cash_paid` = total, change 0 | E2E, API, Unit |
| POS-12 | Inactive product in the cart | 422 | API |
| POS-13 | Cashier response | No `cost_total`; product `cost_price` is 0 | API, Postman |
| POS-14 | Scan before the product list has loaded | "Daftar produk masih dimuat", code kept | Manual |
| POS-15 | More than 100 products | All shown on the cashier screen | Manual (112 products) |

### Void and history
| ID | Case | Expected | Automated |
|---|---|---|---|
| VOID-01 | Cashier tries to void | 403; button not shown | API, Postman |
| VOID-02 | Void without a reason | "Tulis alasan pembatalan…" / 422 | E2E, API, Postman |
| VOID-03 | Owner voids | Status void, who and why recorded, stock returned, ledger `void` entry | E2E, API, Postman |
| VOID-04 | Void twice | 422 | API |
| HIST-01 | Cashier lists sales | Only their own; another cashier's sale is 404 | API |

### Products and stock
| ID | Case | Expected | Automated |
|---|---|---|---|
| PRD-01 | Submit the empty product form | Errors on name and SKU, focus on first error | E2E |
| PRD-02 | Fix a field | Its error disappears; margin hint shown | E2E |
| PRD-03 | Duplicate SKU (any case) | "SKU sudah dipakai produk lain" on the field | E2E, API, Postman |
| PRD-04 | Send `stock` in a product request | 400 | API, Postman |
| STK-01 | Goods received with a cost | Stock up, product cost price updated | E2E, API, Postman |
| STK-02 | Correction without a reason | 422 on note | API |
| STK-03 | Correction below zero | "Stok sekarang n, tidak bisa dikurangi m" | E2E, API |
| STK-04 | Ledger always equals stock | Sum of movements = product stock | API, seed check |

### Reports
| ID | Case | Expected | Automated |
|---|---|---|---|
| RPT-01 | Summary after a sale and a void | Void excluded from revenue/profit, counted in void_count | API |
| RPT-02 | Days without sales | Still in the daily series with 0 | API, Postman |
| RPT-03 | `from` after `to` | 400 | API |
| RPT-04 | Chart has a table view and keyboard-focusable days | Visible table, tooltips on focus | Manual |

## 4. Defects found during development

| ID | Severity | Found by | Description | Status |
|---|---|---|---|---|
| D-01 | Medium | Playwright (AUTH-06) | After signing in from a redirect, the user was sent to the home page instead of the page they asked for. The `/login` route redirected home as soon as the user was set, before the sign-in code could navigate back. | Fixed |
| D-02 | Medium | Playwright (POS, QRIS test) | A barcode scanned right after opening the cashier screen, before the product list had loaded, was reported as "product not found". | Fixed |
| D-03 | Low | Playwright (PRD-02) | Field errors in the product form stayed after the field was corrected, hiding the margin hint. | Fixed |
| D-04 | High | Code review while writing E2E | The cashier screen and stock form only loaded the first 100 products (the API page limit); a shop with more products could not sell the rest. | Fixed, verified with 112 products |
| D-05 | Low | Manual, 1366px | Filter dropdowns on the sales page stretched to full width. | Fixed |
| D-06 | Medium | Seed data review | The demo shop sold out five products because it never restocked; restocking every four days was added so only a few items are low. | Fixed |
