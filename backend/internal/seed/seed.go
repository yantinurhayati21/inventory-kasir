// Package seed fills an empty database with a demo shop: users, products and
// two weeks of sales, so the live demo has real-looking reports. It does
// nothing if the demo owner already exists.
package seed

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"time"

	"github.com/yantinurhayati21/inventory-kasir/backend/internal/auth"
	"github.com/yantinurhayati21/inventory-kasir/backend/internal/domain"
	"github.com/yantinurhayati21/inventory-kasir/backend/internal/store"
)

// Public demo logins, shown on the sign-in page.
const (
	OwnerEmail   = "pemilik@stokkasir.test"
	CashierEmail = "kasir@stokkasir.test"
	DemoPassword = "demo12345"
)

type productSpec struct {
	sku, name, category, unit string
	cost, price               int64
	stock, min                int
}

var products = []productSpec{
	{"MNM-001", "Air Mineral 600ml", "Minuman", "botol", 2500, 3500, 240, 48},
	{"MNM-002", "Teh Botol 350ml", "Minuman", "botol", 3800, 5000, 120, 24},
	{"MNM-003", "Kopi Sachet Susu", "Minuman", "sachet", 1200, 2000, 200, 40},
	{"MNM-004", "Susu UHT Cokelat 200ml", "Minuman", "kotak", 4500, 6000, 96, 24},
	{"MNM-005", "Minuman Isotonik 500ml", "Minuman", "botol", 5500, 7500, 30, 12},
	{"MNM-006", "Teh Celup isi 25", "Minuman", "kotak", 5000, 7000, 40, 10},
	{"SNK-001", "Keripik Singkong 100g", "Makanan Ringan", "bungkus", 6000, 8500, 60, 12},
	{"SNK-002", "Biskuit Kelapa 200g", "Makanan Ringan", "bungkus", 7500, 10000, 48, 12},
	{"SNK-003", "Wafer Cokelat", "Makanan Ringan", "bungkus", 1600, 2500, 150, 30},
	{"SNK-004", "Kacang Atom 140g", "Makanan Ringan", "bungkus", 8000, 11000, 12, 8},
	{"SNK-005", "Roti Tawar", "Makanan Ringan", "bungkus", 13000, 16500, 24, 6},
	{"SMB-001", "Beras Premium 5kg", "Sembako", "karung", 68000, 76000, 30, 8},
	{"SMB-002", "Minyak Goreng 1L", "Sembako", "pouch", 15500, 18000, 60, 15},
	{"SMB-003", "Gula Pasir 1kg", "Sembako", "kg", 15000, 17500, 50, 12},
	{"SMB-004", "Telur Ayam", "Sembako", "butir", 2000, 2500, 300, 60},
	{"SMB-005", "Mi Instan Goreng", "Sembako", "bungkus", 2700, 3500, 280, 60},
	{"SMB-006", "Mi Instan Kuah Ayam", "Sembako", "bungkus", 2600, 3300, 200, 40},
	{"SMB-007", "Tepung Terigu 1kg", "Sembako", "kg", 11000, 13500, 18, 10},
	{"SMB-008", "Kecap Manis 520ml", "Sembako", "botol", 19000, 23000, 20, 6},
	{"RMH-001", "Sabun Mandi Batang", "Kebutuhan Rumah", "pcs", 3500, 5000, 72, 12},
	{"RMH-002", "Sampo Sachet", "Kebutuhan Rumah", "sachet", 900, 1500, 120, 24},
	{"RMH-003", "Pasta Gigi 190g", "Kebutuhan Rumah", "pcs", 11500, 14500, 14, 6},
	{"RMH-004", "Deterjen Bubuk 800g", "Kebutuhan Rumah", "bungkus", 17000, 21000, 10, 8},
	{"RMH-005", "Tisu Wajah 250 lembar", "Kebutuhan Rumah", "pak", 12000, 15000, 20, 6},
}

// popular products are picked more often, like in a real warung.
var weights = map[string]int{"MNM-001": 10, "SMB-005": 9, "SMB-004": 8, "MNM-003": 8, "SMB-006": 6, "SNK-003": 6, "MNM-002": 5, "RMH-002": 5}

func Run(ctx context.Context, st *store.Store, timezone string) (bool, error) {
	if _, err := st.UserByEmail(ctx, OwnerEmail); err == nil {
		return false, nil
	} else if !errors.Is(err, store.ErrNotFound) {
		return false, err
	}
	loc, err := time.LoadLocation(timezone)
	if err != nil {
		return false, err
	}
	hash, err := auth.HashPassword(DemoPassword)
	if err != nil {
		return false, err
	}
	owner, err := st.CreateUser(ctx, "Sari Rahayu", OwnerEmail, hash, domain.RoleOwner)
	if err != nil {
		return false, err
	}
	dewi, err := st.CreateUser(ctx, "Dewi Lestari", CashierEmail, hash, domain.RoleCashier)
	if err != nil {
		return false, err
	}
	andi, err := st.CreateUser(ctx, "Andi Pratama", "kasir2@stokkasir.test", hash, domain.RoleCashier)
	if err != nil {
		return false, err
	}
	cashiers := []int64{dewi.ID, dewi.ID, andi.ID}

	now := time.Now().In(loc)
	start := time.Date(now.Year(), now.Month(), now.Day(), 8, 0, 0, 0, loc).AddDate(0, 0, -14)
	pool := st.Pool()

	cats := map[string]int64{}
	var ids []int64
	var bag []int64 // product ids repeated by weight
	for i, p := range products {
		if _, ok := cats[p.category]; !ok {
			c, err := st.CreateCategory(ctx, p.category)
			if err != nil {
				return false, err
			}
			cats[p.category] = c.ID
		}
		catID := cats[p.category]
		in := domain.ProductInput{SKU: p.sku, Barcode: ean13(fmt.Sprintf("899%09d", 100000+i*37)), Name: p.name,
			CategoryID: &catID, Unit: p.unit, CostPrice: p.cost, SellPrice: p.price, MinStock: p.min}
		in.Normalize()
		prod, err := st.CreateProduct(ctx, in)
		if err != nil {
			return false, fmt.Errorf("seed product %s: %w", p.sku, err)
		}
		cost := p.cost
		m, err := st.AdjustStock(ctx, domain.StockInput{ProductID: prod.ID, Type: "in", Qty: p.stock, UnitCost: &cost, Note: "Stok awal"}, owner.ID)
		if err != nil {
			return false, err
		}
		if _, err := pool.Exec(ctx, `UPDATE stock_movements SET created_at = $2 WHERE id = $1`, m.ID, start.Add(-time.Hour)); err != nil {
			return false, err
		}
		ids = append(ids, prod.ID)
		w := weights[p.sku]
		if w == 0 {
			w = 2
		}
		for range w {
			bag = append(bag, prod.ID)
		}
	}

	rng := rand.New(rand.NewPCG(20261221, 7))
	methods := []string{"cash", "cash", "cash", "cash", "cash", "cash", "qris", "qris", "qris", "transfer"}
	var voidCandidate int64

	for day := 0; day <= 14; day++ {
		date := start.AddDate(0, 0, day)
		// Every 4 days the owner shops at the wholesaler before opening.
		// A few items are left out of the last trips so the demo shows
		// low-stock warnings.
		if day > 0 && day%4 == 0 {
			if err := restock(ctx, st, ids, owner.ID, day >= 8, date.Add(-90*time.Minute)); err != nil {
				return false, err
			}
		}
		n := 14 + rng.IntN(10)
		if wd := date.Weekday(); wd == time.Saturday || wd == time.Sunday {
			n += 8
		}
		// Spread sales between 07:00 and 21:00; today only up to now.
		open := time.Date(date.Year(), date.Month(), date.Day(), 7, 0, 0, 0, loc)
		closeAt := open.Add(14 * time.Hour)
		if day == 14 {
			if now.Before(open.Add(time.Hour)) {
				open = now.Add(-90 * time.Minute)
			}
			closeAt = now.Add(-2 * time.Minute)
			n = max(4, int(float64(n)*closeAt.Sub(open).Hours()/14))
		}
		times := make([]time.Time, n)
		span := closeAt.Sub(open)
		for i := range times {
			times[i] = open.Add(time.Duration(rng.Int64N(int64(span))))
		}
		sortTimes(times)

		for i, at := range times {
			lines := 1 + rng.IntN(4)
			var items []domain.SaleItemInput
			for range lines {
				id := bag[rng.IntN(len(bag))]
				qty := 1 + rng.IntN(3)
				if rng.IntN(5) == 0 {
					qty += 2
				}
				items = append(items, domain.SaleItemInput{ProductID: id, Qty: qty})
			}
			method := methods[rng.IntN(len(methods))]
			in := domain.SaleInput{Items: items, PaymentMethod: method}
			in.Normalize()
			if rng.IntN(12) == 0 {
				in.Discount = 1000
			}
			in.CashPaid = 1 << 40 // replaced below once we know the total
			sale, err := st.Checkout(ctx, in, cashiers[(day+i)%len(cashiers)])
			var short *domain.StockShortage
			if errors.As(err, &short) {
				continue // stock ran out in the simulation; a real cashier would remove the item
			}
			if err != nil {
				return false, fmt.Errorf("seed sale: %w", err)
			}
			cashPaid, change := sale.Total, int64(0)
			if method == "cash" {
				cashPaid = roundUpCash(sale.Total, rng)
				change = cashPaid - sale.Total
			}
			if _, err := pool.Exec(ctx, `UPDATE sales SET created_at = $2, cash_paid = $3, change_amount = $4 WHERE id = $1`,
				sale.ID, at, cashPaid, change); err != nil {
				return false, err
			}
			if _, err := pool.Exec(ctx, `UPDATE stock_movements SET created_at = $2 WHERE sale_id = $1`, sale.ID, at); err != nil {
				return false, err
			}
			if day == 12 && voidCandidate == 0 {
				voidCandidate = sale.ID
			}
		}

	}

	if voidCandidate != 0 {
		if _, err := st.VoidSale(ctx, voidCandidate, owner.ID, "Salah input jumlah barang"); err != nil {
			return false, err
		}
		if _, err := pool.Exec(ctx, `
			UPDATE sales SET voided_at = created_at + interval '5 minutes' WHERE id = $1`, voidCandidate); err != nil {
			return false, err
		}
		if _, err := pool.Exec(ctx, `
			UPDATE stock_movements m SET created_at = s.voided_at FROM sales s
			WHERE m.sale_id = s.id AND m.type = 'void' AND s.id = $1`, voidCandidate); err != nil {
			return false, err
		}
	}

	// A broken item written off, so the ledger shows an adjustment.
	adj, err := st.AdjustStock(ctx, domain.StockInput{ProductID: ids[12], Type: "adjust", Qty: -1, Note: "Kemasan bocor"}, owner.ID)
	if err != nil {
		return false, err
	}
	if _, err := pool.Exec(ctx, `UPDATE stock_movements SET created_at = now() - interval '3 hours' WHERE id = $1`, adj.ID); err != nil {
		return false, err
	}

	// Sales were created "now" and moved back in time, so renumber them by
	// their real local date and reset the daily counters to match.
	// Two steps, because the number column is unique: first move every
	// number out of the way, then assign the final ones.
	if _, err := pool.Exec(ctx, `UPDATE sales SET number = 'TMP-' || id`); err != nil {
		return false, err
	}
	if _, err := pool.Exec(ctx, `
		WITH n AS (
			SELECT id, (created_at AT TIME ZONE $1)::date AS d,
			       row_number() OVER (PARTITION BY (created_at AT TIME ZONE $1)::date ORDER BY created_at, id) AS rn
			FROM sales
		)
		UPDATE sales s SET number = 'TRX-' || to_char(n.d, 'YYYYMMDD') || '-' || lpad(n.rn::text, 4, '0')
		FROM n WHERE n.id = s.id`, timezone); err != nil {
		return false, err
	}
	if _, err := pool.Exec(ctx, `UPDATE stock_movements m SET note = s.number FROM sales s WHERE m.sale_id = s.id AND m.type = 'sale'`); err != nil {
		return false, err
	}
	if _, err := pool.Exec(ctx, `UPDATE stock_movements m SET note = 'Batal ' || s.number || ': ' || s.void_reason FROM sales s WHERE m.sale_id = s.id AND m.type = 'void'`); err != nil {
		return false, err
	}
	if _, err := pool.Exec(ctx, `DELETE FROM sale_counters`); err != nil {
		return false, err
	}
	_, err = pool.Exec(ctx, `
		INSERT INTO sale_counters (day, last)
		SELECT (created_at AT TIME ZONE $1)::date, count(*) FROM sales GROUP BY 1`, timezone)
	return err == nil, err
}

var keepLow = map[string]bool{"SNK-004": true, "RMH-004": true, "SMB-007": true, "MNM-002": true}

// restock tops up every product that is under twice its minimum.
func restock(ctx context.Context, st *store.Store, ids []int64, ownerID int64, skipKeepLow bool, at time.Time) error {
	for i, spec := range products {
		if skipKeepLow && keepLow[spec.sku] {
			continue
		}
		p, err := st.GetProduct(ctx, ids[i])
		if err != nil {
			return err
		}
		target := max(spec.stock, spec.min*5)
		if p.Stock >= spec.min*2 || p.Stock >= target {
			continue
		}
		cost := spec.cost
		m, err := st.AdjustStock(ctx, domain.StockInput{ProductID: p.ID, Type: "in", Qty: target - p.Stock, UnitCost: &cost, Note: "Belanja dari agen"}, ownerID)
		if err != nil {
			return err
		}
		if _, err := st.Pool().Exec(ctx, `UPDATE stock_movements SET created_at = $2 WHERE id = $1`, m.ID, at); err != nil {
			return err
		}
	}
	return nil
}

// roundUpCash picks a realistic note the customer hands over.
func roundUpCash(total int64, rng *rand.Rand) int64 {
	if rng.IntN(4) == 0 {
		return total // exact money
	}
	for _, note := range []int64{5000, 10000, 20000, 50000, 100000} {
		if total <= note {
			return note
		}
	}
	return (total/50000 + 1) * 50000
}

func sortTimes(t []time.Time) {
	for i := 1; i < len(t); i++ {
		for j := i; j > 0 && t[j].Before(t[j-1]); j-- {
			t[j], t[j-1] = t[j-1], t[j]
		}
	}
}

// ean13 appends the check digit to a 12-digit code.
func ean13(code12 string) string {
	sum := 0
	for i, r := range code12 {
		d := int(r - '0')
		if i%2 == 1 {
			d *= 3
		}
		sum += d
	}
	return code12 + fmt.Sprint((10-sum%10)%10)
}
