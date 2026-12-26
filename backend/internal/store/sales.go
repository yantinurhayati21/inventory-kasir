package store

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/yantinurhayati21/inventory-kasir/backend/internal/domain"
)

type SaleItem struct {
	ProductID   int64  `json:"product_id"`
	ProductName string `json:"product_name"`
	Unit        string `json:"unit"`
	Qty         int    `json:"qty"`
	UnitPrice   int64  `json:"unit_price"`
	LineTotal   int64  `json:"line_total"`
}

type Sale struct {
	ID            int64      `json:"id"`
	Number        string     `json:"number"`
	Cashier       UserRef    `json:"cashier"`
	Subtotal      int64      `json:"subtotal"`
	Discount      int64      `json:"discount"`
	Total         int64      `json:"total"`
	CostTotal     int64      `json:"-"` // never sent to cashiers; owners see profit in reports
	PaymentMethod string     `json:"payment_method"`
	CashPaid      int64      `json:"cash_paid"`
	Change        int64      `json:"change"`
	Status        string     `json:"status"`
	VoidReason    *string    `json:"void_reason"`
	VoidedBy      *UserRef   `json:"voided_by"`
	VoidedAt      *time.Time `json:"voided_at"`
	ItemCount     int        `json:"item_count"`
	Items         []SaleItem `json:"items,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
}

const saleSelect = `
SELECT s.id, s.number, c.id, c.name, s.subtotal, s.discount, s.total, s.cost_total, s.payment_method,
       s.cash_paid, s.change_amount, s.status, s.void_reason, v.id, v.name, s.voided_at,
       (SELECT coalesce(sum(qty), 0) FROM sale_items i WHERE i.sale_id = s.id), s.created_at
FROM sales s
JOIN users c ON c.id = s.cashier_id
LEFT JOIN users v ON v.id = s.voided_by`

func scanSale(row pgx.Row) (Sale, error) {
	var s Sale
	var vID *int64
	var vName *string
	err := row.Scan(&s.ID, &s.Number, &s.Cashier.ID, &s.Cashier.Name, &s.Subtotal, &s.Discount, &s.Total, &s.CostTotal,
		&s.PaymentMethod, &s.CashPaid, &s.Change, &s.Status, &s.VoidReason, &vID, &vName, &s.VoidedAt, &s.ItemCount, &s.CreatedAt)
	if err != nil {
		return Sale{}, mapNoRows(err)
	}
	if vID != nil {
		s.VoidedBy = &UserRef{ID: *vID, Name: *vName}
	}
	return s, nil
}

// Checkout records a sale. Inside one transaction it locks the products in
// the cart (in id order, so two checkouts cannot deadlock), checks stock,
// takes prices from the database, writes the sale, its lines and the stock
// ledger, and lowers stock. Either everything is saved or nothing is.
func (s *Store) Checkout(ctx context.Context, in domain.SaleInput, cashierID int64) (Sale, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Sale{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	ids := make([]int64, len(in.Items))
	for i, it := range in.Items {
		ids[i] = it.ProductID
	}
	rows, err := tx.Query(ctx, `
		SELECT id, name, unit, sell_price, cost_price, stock, active
		FROM products WHERE id = ANY($1) ORDER BY id FOR UPDATE`, ids)
	if err != nil {
		return Sale{}, err
	}
	type prod struct {
		name, unit  string
		price, cost int64
		stock       int
		active      bool
	}
	found := map[int64]prod{}
	for rows.Next() {
		var id int64
		var p prod
		if err := rows.Scan(&id, &p.name, &p.unit, &p.price, &p.cost, &p.stock, &p.active); err != nil {
			rows.Close()
			return Sale{}, err
		}
		found[id] = p
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return Sale{}, err
	}

	shortage := &domain.StockShortage{}
	lines := make([]domain.Line, len(in.Items))
	for i, it := range in.Items {
		p, ok := found[it.ProductID]
		if !ok || !p.active {
			return Sale{}, domain.FieldErrors{"items": "Ada produk yang tidak ditemukan atau sudah tidak dijual"}
		}
		if p.stock < it.Qty {
			shortage.Items = append(shortage.Items, domain.ShortItem{ProductID: it.ProductID, Name: p.name, Requested: it.Qty, Available: p.stock})
		}
		lines[i] = domain.Line{Qty: it.Qty, UnitPrice: p.price, UnitCost: p.cost}
	}
	if len(shortage.Items) > 0 {
		return Sale{}, shortage
	}
	t, err := domain.CalcTotals(lines, in.Discount, in.PaymentMethod, in.CashPaid)
	if err != nil {
		return Sale{}, err
	}

	// Receipt number: TRX-<shop's local date>-<nth sale of that day>.
	var day time.Time
	var n int
	if err := tx.QueryRow(ctx, `
		INSERT INTO sale_counters (day, last) VALUES ((now() AT TIME ZONE $1)::date, 1)
		ON CONFLICT (day) DO UPDATE SET last = sale_counters.last + 1
		RETURNING day, last`, s.tz).Scan(&day, &n); err != nil {
		return Sale{}, err
	}
	number := fmt.Sprintf("TRX-%s-%04d", day.Format("20060102"), n)

	var saleID int64
	if err := tx.QueryRow(ctx, `
		INSERT INTO sales (number, cashier_id, subtotal, discount, total, cost_total, payment_method, cash_paid, change_amount)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING id`,
		number, cashierID, t.Subtotal, t.Discount, t.Total, t.CostTotal, in.PaymentMethod, t.CashPaid, t.Change).Scan(&saleID); err != nil {
		return Sale{}, err
	}

	for i, it := range in.Items {
		p, l := found[it.ProductID], lines[i]
		if _, err := tx.Exec(ctx, `
			INSERT INTO sale_items (sale_id, product_id, product_name, unit, qty, unit_price, unit_cost, line_total)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
			saleID, it.ProductID, p.name, p.unit, it.Qty, l.UnitPrice, l.UnitCost, int64(it.Qty)*l.UnitPrice); err != nil {
			return Sale{}, err
		}
		var after int
		if err := tx.QueryRow(ctx,
			`UPDATE products SET stock = stock - $2, updated_at = now() WHERE id = $1 RETURNING stock`,
			it.ProductID, it.Qty).Scan(&after); err != nil {
			return Sale{}, err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO stock_movements (product_id, type, qty, stock_after, sale_id, user_id, note)
			VALUES ($1, 'sale', $2, $3, $4, $5, $6)`,
			it.ProductID, -it.Qty, after, saleID, cashierID, number); err != nil {
			return Sale{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return Sale{}, err
	}
	return s.GetSale(ctx, saleID, nil)
}

// GetSale returns a sale with its lines. If onlyCashier is set, sales by
// other cashiers are reported as not found.
func (s *Store) GetSale(ctx context.Context, id int64, onlyCashier *int64) (Sale, error) {
	sale, err := scanSale(s.pool.QueryRow(ctx, saleSelect+` WHERE s.id = $1`, id))
	if err != nil {
		return Sale{}, err
	}
	if onlyCashier != nil && sale.Cashier.ID != *onlyCashier {
		return Sale{}, ErrNotFound
	}
	rows, err := s.pool.Query(ctx, `
		SELECT product_id, product_name, unit, qty, unit_price, line_total
		FROM sale_items WHERE sale_id = $1 ORDER BY id`, id)
	if err != nil {
		return Sale{}, err
	}
	defer rows.Close()
	sale.Items = []SaleItem{}
	for rows.Next() {
		var it SaleItem
		if err := rows.Scan(&it.ProductID, &it.ProductName, &it.Unit, &it.Qty, &it.UnitPrice, &it.LineTotal); err != nil {
			return Sale{}, err
		}
		sale.Items = append(sale.Items, it)
	}
	return sale, rows.Err()
}

type SaleFilter struct {
	From, To  string // YYYY-MM-DD in shop time, inclusive
	CashierID *int64
	Status    string
	Query     string // receipt number
	Page      int
	PageSize  int
}

type SaleList struct {
	Items    []Sale `json:"items"`
	Total    int    `json:"total"`
	Page     int    `json:"page"`
	PageSize int    `json:"page_size"`
	// Sum of completed sales matching the filter (all pages).
	Revenue int64 `json:"revenue"`
}

func (s *Store) ListSales(ctx context.Context, f SaleFilter) (SaleList, error) {
	args := []any{s.tz}
	arg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}
	var where []string
	if f.From != "" {
		where = append(where, "(s.created_at AT TIME ZONE $1)::date >= "+arg(f.From)+"::date")
	}
	if f.To != "" {
		where = append(where, "(s.created_at AT TIME ZONE $1)::date <= "+arg(f.To)+"::date")
	}
	if f.CashierID != nil {
		where = append(where, "s.cashier_id = "+arg(*f.CashierID))
	}
	if f.Status != "" {
		where = append(where, "s.status = "+arg(f.Status))
	}
	if q := strings.TrimSpace(f.Query); q != "" {
		where = append(where, "s.number ILIKE "+arg("%"+strings.NewReplacer(`%`, `\%`, `_`, `\_`).Replace(q)+"%"))
	}
	whereSQL := " WHERE $1::text IS NOT NULL" // keeps $1 used even with no filters
	if len(where) > 0 {
		whereSQL += " AND " + strings.Join(where, " AND ")
	}

	out := SaleList{Page: f.Page, PageSize: f.PageSize, Items: []Sale{}}
	if err := s.pool.QueryRow(ctx,
		`SELECT count(*), coalesce(sum(total) FILTER (WHERE status = 'completed'), 0) FROM sales s`+whereSQL, args...).
		Scan(&out.Total, &out.Revenue); err != nil {
		return out, err
	}
	rows, err := s.pool.Query(ctx, saleSelect+whereSQL+" ORDER BY s.created_at DESC, s.id DESC LIMIT "+
		arg(f.PageSize)+" OFFSET "+arg((f.Page-1)*f.PageSize), args...)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		sale, err := scanSale(rows)
		if err != nil {
			return out, err
		}
		out.Items = append(out.Items, sale)
	}
	return out, rows.Err()
}

// VoidSale cancels a completed sale and puts its items back in stock.
func (s *Store) VoidSale(ctx context.Context, id, userID int64, reason string) (Sale, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Sale{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	var status, number string
	if err := tx.QueryRow(ctx, `SELECT status, number FROM sales WHERE id = $1 FOR UPDATE`, id).Scan(&status, &number); err != nil {
		return Sale{}, mapNoRows(err)
	}
	if status == "void" {
		return Sale{}, domain.FieldErrors{"status": "Transaksi ini sudah dibatalkan"}
	}
	rows, err := tx.Query(ctx, `SELECT product_id, qty FROM sale_items WHERE sale_id = $1 ORDER BY product_id`, id)
	if err != nil {
		return Sale{}, err
	}
	type line struct {
		productID int64
		qty       int
	}
	var lines []line
	for rows.Next() {
		var l line
		if err := rows.Scan(&l.productID, &l.qty); err != nil {
			rows.Close()
			return Sale{}, err
		}
		lines = append(lines, l)
	}
	rows.Close()

	for _, l := range lines {
		var after int
		if err := tx.QueryRow(ctx, `UPDATE products SET stock = stock + $2, updated_at = now() WHERE id = $1 RETURNING stock`,
			l.productID, l.qty).Scan(&after); err != nil {
			return Sale{}, err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO stock_movements (product_id, type, qty, stock_after, sale_id, user_id, note)
			VALUES ($1, 'void', $2, $3, $4, $5, $6)`,
			l.productID, l.qty, after, id, userID, "Batal "+number+": "+reason); err != nil {
			return Sale{}, err
		}
	}
	if _, err := tx.Exec(ctx, `
		UPDATE sales SET status = 'void', void_reason = $2, voided_by = $3, voided_at = now() WHERE id = $1`,
		id, reason, userID); err != nil {
		return Sale{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Sale{}, err
	}
	return s.GetSale(ctx, id, nil)
}
