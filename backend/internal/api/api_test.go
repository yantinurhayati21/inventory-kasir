package api_test

// Integration tests: they run the real router against a real PostgreSQL
// database. Set TEST_DATABASE_URL to a throwaway database whose name contains
// "test" (the schema is wiped first). Without it the tests are skipped.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yantinurhayati21/inventory-kasir/backend/internal/api"
	"github.com/yantinurhayati21/inventory-kasir/backend/internal/auth"
	"github.com/yantinurhayati21/inventory-kasir/backend/internal/db"
	"github.com/yantinurhayati21/inventory-kasir/backend/internal/store"
)

type env struct {
	t     *testing.T
	srv   *httptest.Server
	pool  *pgxpool.Pool
	st    *store.Store
	owner *client
	kasir *client
}

type client struct {
	t     *testing.T
	base  string
	token string
}

func (c *client) do(method, path string, body any) (int, map[string]any) {
	c.t.Helper()
	var r io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, c.base+path, r)
	req.Header.Set("Content-Type", "application/json")
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Error(err)
		return 0, nil
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	out := map[string]any{}
	if len(raw) > 0 && raw[0] == '{' {
		_ = json.Unmarshal(raw, &out)
	} else if len(raw) > 0 {
		var arr []any
		_ = json.Unmarshal(raw, &arr)
		out["items"] = arr
	}
	return res.StatusCode, out
}

func (c *client) must(want int, method, path string, body any) map[string]any {
	c.t.Helper()
	code, out := c.do(method, path, body)
	if code != want {
		c.t.Fatalf("%s %s: want %d, got %d %v", method, path, want, code, out)
	}
	return out
}

func setup(t *testing.T) *env {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping integration tests")
	}
	if !strings.Contains(url, "test") {
		t.Fatal("refusing to wipe a database whose URL does not contain \"test\"")
	}
	ctx := context.Background()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	pool, err := db.Connect(ctx, url, log)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := pool.Exec(ctx, `DROP SCHEMA public CASCADE; CREATE SCHEMA public;`); err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	st := store.New(pool, "Asia/Jakarta")
	srv := httptest.NewServer(api.NewRouter(api.Deps{
		Store:       st,
		Tokens:      auth.NewTokenManager("test-secret", time.Hour),
		Logger:      log,
		CORSOrigins: []string{"http://localhost:5174"},
	}))
	t.Cleanup(srv.Close)

	hash, _ := auth.HashPassword("password123")
	if _, err := st.CreateUser(ctx, "Pemilik", "owner@test.local", hash, "owner"); err != nil {
		t.Fatal(err)
	}
	e := &env{t: t, srv: srv, pool: pool, st: st}
	e.owner = e.login("owner@test.local")
	e.owner.must(201, "POST", "/api/users", map[string]string{"name": "Kasir Satu", "email": "kasir@test.local", "password": "password123"})
	e.kasir = e.login("kasir@test.local")
	return e
}

func (e *env) login(email string) *client {
	c := &client{t: e.t, base: e.srv.URL}
	out := c.must(200, "POST", "/api/auth/login", map[string]string{"email": email, "password": "password123"})
	c.token = out["token"].(string)
	return c
}

// product creates a product and receives stock for it; returns its id.
func (e *env) product(sku string, price, cost int64, stock int) float64 {
	e.t.Helper()
	p := e.owner.must(201, "POST", "/api/products", map[string]any{
		"sku": sku, "name": "Produk " + sku, "sell_price": price, "cost_price": cost, "min_stock": 2,
	})
	id := p["id"].(float64)
	if stock > 0 {
		e.owner.must(201, "POST", "/api/stock/movements", map[string]any{"product_id": id, "type": "in", "qty": stock})
	}
	return id
}

func (e *env) stock(id float64) int {
	e.t.Helper()
	return int(e.owner.must(200, "GET", fmt.Sprintf("/api/products/%d", int64(id)), nil)["stock"].(float64))
}

func errCode(body map[string]any) string {
	if e, ok := body["error"].(map[string]any); ok {
		return e["code"].(string)
	}
	return ""
}

func field(body map[string]any, name string) string {
	if e, ok := body["error"].(map[string]any); ok {
		if f, ok := e["fields"].(map[string]any); ok {
			s, _ := f[name].(string)
			return s
		}
	}
	return ""
}

func TestAuthAndRoles(t *testing.T) {
	e := setup(t)
	anon := &client{t: t, base: e.srv.URL}

	if code, _ := anon.do("GET", "/api/products", nil); code != 401 {
		t.Fatalf("no token: want 401, got %d", code)
	}
	if code, body := anon.do("POST", "/api/auth/login", map[string]string{"email": "kasir@test.local", "password": "salah-sekali"}); code != 401 || errCode(body) != "unauthorized" {
		t.Fatalf("wrong password: want 401, got %d %v", code, body)
	}
	if code, _ := anon.do("POST", "/api/auth/register", map[string]string{}); code != 404 {
		t.Fatalf("there is no public sign-up: want 404, got %d", code)
	}

	me := e.kasir.must(200, "GET", "/api/auth/me", nil)
	if me["role"] != "cashier" {
		t.Fatalf("new users default to cashier, got %v", me["role"])
	}

	// Owner-only routes are refused to a cashier.
	for _, r := range [][2]string{{"GET", "/api/reports/summary"}, {"GET", "/api/users"}, {"POST", "/api/products"}, {"GET", "/api/stock/movements"}} {
		if code, body := e.kasir.do(r[0], r[1], map[string]any{}); code != 403 || errCode(body) != "forbidden" {
			t.Errorf("cashier %s %s: want 403, got %d %v", r[0], r[1], code, body)
		}
	}

	// Cashiers can see products but not purchase prices.
	id := e.product("MNM-001", 3500, 2500, 10)
	list := e.kasir.must(200, "GET", "/api/products", nil)
	p := list["items"].([]any)[0].(map[string]any)
	if p["cost_price"].(float64) != 0 || p["sell_price"].(float64) != 3500 {
		t.Fatalf("cashier should see the sell price but not the cost: %v", p)
	}
	if got := e.owner.must(200, "GET", fmt.Sprintf("/api/products/%d", int64(id)), nil); got["cost_price"].(float64) != 2500 {
		t.Fatalf("owner should see the cost price: %v", got)
	}

	// Barcode lookup used by the scanner.
	e.owner.must(200, "PUT", fmt.Sprintf("/api/products/%d", int64(id)), map[string]any{
		"sku": "MNM-001", "barcode": "8991002101234", "name": "Air Mineral", "sell_price": 3500, "cost_price": 2500, "min_stock": 2,
	})
	if got := e.kasir.must(200, "GET", "/api/products?barcode=8991002101234", nil); got["total"].(float64) != 1 {
		t.Fatalf("barcode lookup: %v", got)
	}

	// A deactivated cashier is locked out at once, even with a valid token.
	users := e.owner.must(200, "GET", "/api/users", nil)["items"].([]any)
	var kasirID float64
	for _, u := range users {
		if u.(map[string]any)["email"] == "kasir@test.local" {
			kasirID = u.(map[string]any)["id"].(float64)
		}
	}
	e.owner.must(200, "PATCH", fmt.Sprintf("/api/users/%d", int64(kasirID)), map[string]bool{"active": false})
	if code, _ := e.kasir.do("GET", "/api/products", nil); code != 401 {
		t.Fatalf("deactivated cashier: want 401, got %d", code)
	}
	// The owner cannot lock themselves out.
	me = e.owner.must(200, "GET", "/api/auth/me", nil)
	if code, body := e.owner.do("PATCH", fmt.Sprintf("/api/users/%d", int64(me["id"].(float64))), map[string]bool{"active": false}); code != 422 || field(body, "active") == "" {
		t.Fatalf("self-deactivate: want 422, got %d %v", code, body)
	}
}

func TestProductValidation(t *testing.T) {
	e := setup(t)
	e.product("SNK-001", 8500, 6000, 0)

	code, body := e.owner.do("POST", "/api/products", map[string]any{"sku": "snk-001", "name": "Duplikat", "sell_price": 1000})
	if code != 422 || field(body, "sku") == "" {
		t.Fatalf("duplicate SKU (case-insensitive): want 422 on sku, got %d %v", code, body)
	}
	code, body = e.owner.do("POST", "/api/products", map[string]any{"sku": "X", "name": "", "sell_price": 0})
	if code != 422 || field(body, "sku") == "" || field(body, "name") == "" || field(body, "sell_price") == "" {
		t.Fatalf("invalid product: want 422 with field errors, got %d %v", code, body)
	}
	// Stock is not a writable product field: it only changes through movements.
	code, _ = e.owner.do("POST", "/api/products", map[string]any{"sku": "SNK-002", "name": "Biskuit", "sell_price": 1000, "stock": 99})
	if code != 400 {
		t.Fatalf("setting stock directly: want 400, got %d", code)
	}
}

func TestCheckout(t *testing.T) {
	e := setup(t)
	air := e.product("MNM-001", 3500, 2500, 20)
	mi := e.product("SMB-005", 3500, 2700, 5)

	// Same product scanned twice becomes one line with qty 3.
	sale := e.kasir.must(201, "POST", "/api/sales", map[string]any{
		"items":          []map[string]any{{"product_id": air, "qty": 2}, {"product_id": mi, "qty": 1}, {"product_id": air, "qty": 1}},
		"discount":       500,
		"payment_method": "cash",
		"cash_paid":      20000,
	})
	if !regexp.MustCompile(`^TRX-\d{8}-0001$`).MatchString(sale["number"].(string)) {
		t.Fatalf("receipt number: %v", sale["number"])
	}
	if sale["subtotal"].(float64) != 14000 || sale["total"].(float64) != 13500 || sale["change"].(float64) != 6500 {
		t.Fatalf("totals: %v", sale)
	}
	if n := len(sale["items"].([]any)); n != 2 {
		t.Fatalf("want 2 merged lines, got %d", n)
	}
	if _, leaked := sale["cost_total"]; leaked {
		t.Fatal("cost_total must not be sent to the cashier")
	}
	if e.stock(air) != 17 || e.stock(mi) != 4 {
		t.Fatalf("stock after sale: air %d mi %d", e.stock(air), e.stock(mi))
	}

	// The next sale gets the next number.
	second := e.kasir.must(201, "POST", "/api/sales", map[string]any{"items": []map[string]any{{"product_id": air, "qty": 1}}, "payment_method": "qris"})
	if !strings.HasSuffix(second["number"].(string), "-0002") || second["cash_paid"].(float64) != 3500 || second["change"].(float64) != 0 {
		t.Fatalf("second sale: %v", second)
	}

	// Prices come from the database; the browser cannot send its own.
	if code, _ := e.kasir.do("POST", "/api/sales", map[string]any{
		"items": []map[string]any{{"product_id": air, "qty": 1, "unit_price": 1}}, "payment_method": "qris",
	}); code != 400 {
		t.Fatalf("client-side price: want 400, got %d", code)
	}

	// Not enough stock: 409 with what is left, and nothing is saved.
	code, body := e.kasir.do("POST", "/api/sales", map[string]any{
		"items": []map[string]any{{"product_id": air, "qty": 1}, {"product_id": mi, "qty": 10}}, "payment_method": "qris",
	})
	if code != 409 || errCode(body) != "insufficient_stock" {
		t.Fatalf("oversell: want 409 insufficient_stock, got %d %v", code, body)
	}
	short := body["error"].(map[string]any)["items"].([]any)[0].(map[string]any)
	if short["available"].(float64) != 4 || short["requested"].(float64) != 10 {
		t.Fatalf("shortage details: %v", short)
	}
	if e.stock(air) != 16 {
		t.Fatalf("a failed sale must not change any stock, air = %d", e.stock(air))
	}

	// Cash below the total.
	code, body = e.kasir.do("POST", "/api/sales", map[string]any{"items": []map[string]any{{"product_id": air, "qty": 3}}, "payment_method": "cash", "cash_paid": 10000})
	if code != 422 || field(body, "cash_paid") != "Uang kurang Rp 500" {
		t.Fatalf("cash short: want 422, got %d %v", code, body)
	}
	// Discount above the subtotal.
	code, body = e.kasir.do("POST", "/api/sales", map[string]any{"items": []map[string]any{{"product_id": air, "qty": 1}}, "payment_method": "qris", "discount": 5000})
	if code != 422 || field(body, "discount") == "" {
		t.Fatalf("discount too big: want 422, got %d %v", code, body)
	}
	// Inactive products cannot be sold.
	e.owner.must(200, "PUT", fmt.Sprintf("/api/products/%d", int64(mi)), map[string]any{"sku": "SMB-005", "name": "Mi", "sell_price": 3500, "active": false})
	if code, body = e.kasir.do("POST", "/api/sales", map[string]any{"items": []map[string]any{{"product_id": mi, "qty": 1}}, "payment_method": "qris"}); code != 422 {
		t.Fatalf("inactive product: want 422, got %d %v", code, body)
	}

	// The ledger explains every unit: 20 in, then 3, 1 out.
	mov := e.owner.must(200, "GET", fmt.Sprintf("/api/stock/movements?product_id=%d", int64(air)), nil)
	if mov["total"].(float64) != 3 {
		t.Fatalf("movements for air: %v", mov)
	}
	last := mov["items"].([]any)[0].(map[string]any)
	if last["type"] != "sale" || last["qty"].(float64) != -1 || last["stock_after"].(float64) != 16 || last["sale_number"] != second["number"] {
		t.Fatalf("latest movement: %v", last)
	}
}

// TestConcurrentCheckoutNoOversell: 30 checkouts for 1 unit each race for
// 10 units in stock. Exactly 10 must succeed and stock must end at 0.
func TestConcurrentCheckoutNoOversell(t *testing.T) {
	e := setup(t)
	id := e.product("PROMO-1", 5000, 4000, 10)
	other := e.product("PROMO-2", 5000, 4000, 100)

	var wg sync.WaitGroup
	var mu sync.Mutex
	codes := map[int]int{}
	numbers := map[string]bool{}
	for i := range 30 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			// Half the carts list the products in the opposite order, to
			// check that locking order cannot deadlock.
			items := []map[string]any{{"product_id": id, "qty": 1}, {"product_id": other, "qty": 1}}
			if i%2 == 1 {
				items[0], items[1] = items[1], items[0]
			}
			code, body := e.kasir.do("POST", "/api/sales", map[string]any{"items": items, "payment_method": "qris"})
			mu.Lock()
			defer mu.Unlock()
			codes[code]++
			if code == 201 {
				numbers[body["number"].(string)] = true
			}
		}()
	}
	wg.Wait()

	if codes[201] != 10 || codes[409] != 20 {
		t.Fatalf("want 10 sales and 20 rejections, got %v", codes)
	}
	if len(numbers) != 10 {
		t.Fatalf("receipt numbers must be unique, got %d distinct", len(numbers))
	}
	if s := e.stock(id); s != 0 {
		t.Fatalf("stock must end at exactly 0, got %d", s)
	}
	if s := e.stock(other); s != 90 {
		t.Fatalf("rejected carts must not touch other products, stock = %d", s)
	}
	var ledger int
	if err := e.pool.QueryRow(context.Background(), `SELECT sum(qty) FROM stock_movements WHERE product_id = $1`, int64(id)).Scan(&ledger); err != nil || ledger != 0 {
		t.Fatalf("ledger sum: %d %v", ledger, err)
	}
}

func TestVoidAndReports(t *testing.T) {
	e := setup(t)
	beras := e.product("SMB-001", 76000, 68000, 10)
	telur := e.product("SMB-004", 2500, 2000, 100)

	a := e.kasir.must(201, "POST", "/api/sales", map[string]any{
		"items": []map[string]any{{"product_id": beras, "qty": 1}, {"product_id": telur, "qty": 10}}, "payment_method": "cash", "cash_paid": 101000,
	})
	b := e.kasir.must(201, "POST", "/api/sales", map[string]any{"items": []map[string]any{{"product_id": beras, "qty": 2}}, "payment_method": "transfer"})

	// Cashiers cannot void, and only see their own sales.
	path := fmt.Sprintf("/api/sales/%d/void", int64(b["id"].(float64)))
	if code, _ := e.kasir.do("POST", path, map[string]string{"reason": "batal"}); code != 403 {
		t.Fatalf("cashier void: want 403, got %d", code)
	}
	e.owner.must(201, "POST", "/api/users", map[string]string{"name": "Kasir Dua", "email": "kasir2@test.local", "password": "password123"})
	kasir2 := e.login("kasir2@test.local")
	if code, _ := kasir2.do("GET", fmt.Sprintf("/api/sales/%d", int64(a["id"].(float64))), nil); code != 404 {
		t.Fatalf("another cashier's sale: want 404, got %d", code)
	}
	if got := kasir2.must(200, "GET", "/api/sales", nil); got["total"].(float64) != 0 {
		t.Fatalf("cashier 2 should see no sales, got %v", got["total"])
	}

	if code, body := e.owner.do("POST", path, map[string]string{"reason": ""}); code != 422 || field(body, "reason") == "" {
		t.Fatalf("void without reason: want 422, got %d %v", code, body)
	}
	voided := e.owner.must(200, "POST", path, map[string]string{"reason": "Pelanggan batal beli"})
	if voided["status"] != "void" || voided["voided_by"] == nil {
		t.Fatalf("void: %v", voided)
	}
	if s := e.stock(beras); s != 9 {
		t.Fatalf("void must return stock: beras = %d, want 9", s)
	}
	if code, _ := e.owner.do("POST", path, map[string]string{"reason": "lagi"}); code != 422 {
		t.Fatalf("double void: want 422, got %d", code)
	}

	sum := e.owner.must(200, "GET", "/api/reports/summary", nil)
	// Only sale a counts: 76000 + 25000; cost 68000 + 20000.
	if sum["revenue"].(float64) != 101000 || sum["transactions"].(float64) != 1 || sum["gross_profit"].(float64) != 13000 ||
		sum["items_sold"].(float64) != 11 || sum["void_count"].(float64) != 1 {
		t.Fatalf("summary: %v", sum)
	}
	if len(sum["daily"].([]any)) != 7 {
		t.Fatalf("daily series should cover 7 days including empty ones: %v", sum["daily"])
	}
	if bp := sum["by_payment"].(map[string]any); bp["cash"].(float64) != 101000 || bp["transfer"].(float64) != 0 {
		t.Fatalf("by_payment: %v", bp)
	}
	top := sum["top_products"].([]any)[0].(map[string]any)
	if top["name"] != "Produk SMB-001" {
		t.Fatalf("top product: %v", top)
	}
	if code, _ := e.owner.do("GET", "/api/reports/summary?from=2026-02-10&to=2026-01-01", nil); code != 400 {
		t.Fatalf("reversed range: want 400, got %d", code)
	}
}

func TestStockAdjustments(t *testing.T) {
	e := setup(t)
	id := e.product("SMB-002", 18000, 15500, 10)

	// Receiving goods at a new cost updates the product's cost price.
	m := e.owner.must(201, "POST", "/api/stock/movements", map[string]any{"product_id": id, "type": "in", "qty": 12, "unit_cost": 16000, "note": "Agen"})
	if m["stock_after"].(float64) != 22 {
		t.Fatalf("stock in: %v", m)
	}
	p := e.owner.must(200, "GET", fmt.Sprintf("/api/products/%d", int64(id)), nil)
	if p["cost_price"].(float64) != 16000 {
		t.Fatalf("cost price should follow the latest purchase: %v", p["cost_price"])
	}

	if code, body := e.owner.do("POST", "/api/stock/movements", map[string]any{"product_id": id, "type": "adjust", "qty": -2}); code != 422 || field(body, "note") == "" {
		t.Fatalf("adjust without reason: want 422, got %d %v", code, body)
	}
	if code, body := e.owner.do("POST", "/api/stock/movements", map[string]any{"product_id": id, "type": "adjust", "qty": -50, "note": "Opname"}); code != 422 || field(body, "qty") == "" {
		t.Fatalf("adjust below zero: want 422, got %d %v", code, body)
	}
	e.owner.must(201, "POST", "/api/stock/movements", map[string]any{"product_id": id, "type": "adjust", "qty": -2, "note": "Kemasan bocor"})
	if s := e.stock(id); s != 20 {
		t.Fatalf("after adjust: %d", s)
	}
	low := e.owner.must(200, "GET", "/api/products?low_stock=1", nil)
	if low["total"].(float64) != 0 {
		t.Fatalf("20 units with min 2 is not low stock: %v", low)
	}
}

func TestCORSPreflight(t *testing.T) {
	e := setup(t)
	req, _ := http.NewRequest("OPTIONS", e.srv.URL+"/api/sales", nil)
	req.Header.Set("Origin", "http://localhost:5174")
	req.Header.Set("Access-Control-Request-Method", "POST")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 204 || res.Header.Get("Access-Control-Allow-Origin") != "http://localhost:5174" {
		t.Fatalf("preflight: %d %v", res.StatusCode, res.Header)
	}
}
