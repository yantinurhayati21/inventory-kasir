package store

import (
	"context"
	"time"
)

type DailyPoint struct {
	Date         string `json:"date"` // YYYY-MM-DD
	Revenue      int64  `json:"revenue"`
	Transactions int    `json:"transactions"`
	GrossProfit  int64  `json:"gross_profit"`
}

type TopProduct struct {
	ProductID int64  `json:"product_id"`
	Name      string `json:"name"`
	Unit      string `json:"unit"`
	Qty       int    `json:"qty"`
	Revenue   int64  `json:"revenue"`
}

type LowStockItem struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Unit     string `json:"unit"`
	Stock    int    `json:"stock"`
	MinStock int    `json:"min_stock"`
}

type Summary struct {
	From           string           `json:"from"`
	To             string           `json:"to"`
	Revenue        int64            `json:"revenue"`
	Transactions   int              `json:"transactions"`
	ItemsSold      int              `json:"items_sold"`
	GrossProfit    int64            `json:"gross_profit"`
	Discounts      int64            `json:"discounts"`
	AvgTicket      int64            `json:"avg_ticket"`
	VoidCount      int              `json:"void_count"`
	Daily          []DailyPoint     `json:"daily"`
	TopProducts    []TopProduct     `json:"top_products"`
	ByPayment      map[string]int64 `json:"by_payment"`
	LowStock       []LowStockItem   `json:"low_stock"`
	LowStockCount  int              `json:"low_stock_count"`
	InventoryValue int64            `json:"inventory_value"` // stock x cost price of active products
	ActiveProducts int              `json:"active_products"`
}

// Summary returns the owner's report for a date range in the shop's timezone.
// Voided sales are excluded from every number except VoidCount.
func (s *Store) Summary(ctx context.Context, from, to string) (Summary, error) {
	sum := Summary{From: from, To: to, ByPayment: map[string]int64{"cash": 0, "qris": 0, "transfer": 0}}
	const inRange = `(created_at AT TIME ZONE $1)::date BETWEEN $2::date AND $3::date`

	err := s.pool.QueryRow(ctx, `
		SELECT coalesce(sum(total) FILTER (WHERE status = 'completed'), 0),
		       count(*) FILTER (WHERE status = 'completed'),
		       coalesce(sum(total - cost_total) FILTER (WHERE status = 'completed'), 0),
		       coalesce(sum(discount) FILTER (WHERE status = 'completed'), 0),
		       count(*) FILTER (WHERE status = 'void')
		FROM sales WHERE `+inRange, s.tz, from, to).
		Scan(&sum.Revenue, &sum.Transactions, &sum.GrossProfit, &sum.Discounts, &sum.VoidCount)
	if err != nil {
		return sum, err
	}
	if sum.Transactions > 0 {
		sum.AvgTicket = sum.Revenue / int64(sum.Transactions)
	}

	if err := s.pool.QueryRow(ctx, `
		SELECT coalesce(sum(i.qty), 0) FROM sale_items i JOIN sales s ON s.id = i.sale_id
		WHERE s.status = 'completed' AND (s.created_at AT TIME ZONE $1)::date BETWEEN $2::date AND $3::date`,
		s.tz, from, to).Scan(&sum.ItemsSold); err != nil {
		return sum, err
	}

	// Every day in the range appears, including days with no sales.
	rows, err := s.pool.Query(ctx, `
		SELECT d::date, coalesce(sum(s.total), 0), count(s.id), coalesce(sum(s.total - s.cost_total), 0)
		FROM generate_series($2::date, $3::date, interval '1 day') d
		LEFT JOIN sales s ON s.status = 'completed' AND (s.created_at AT TIME ZONE $1)::date = d::date
		GROUP BY d ORDER BY d`, s.tz, from, to)
	if err != nil {
		return sum, err
	}
	for rows.Next() {
		var p DailyPoint
		var d time.Time
		if err := rows.Scan(&d, &p.Revenue, &p.Transactions, &p.GrossProfit); err != nil {
			rows.Close()
			return sum, err
		}
		p.Date = d.Format("2006-01-02")
		sum.Daily = append(sum.Daily, p)
	}
	rows.Close()

	rows, err = s.pool.Query(ctx, `
		SELECT i.product_id, i.product_name, i.unit, sum(i.qty), sum(i.line_total)
		FROM sale_items i JOIN sales s ON s.id = i.sale_id
		WHERE s.status = 'completed' AND (s.created_at AT TIME ZONE $1)::date BETWEEN $2::date AND $3::date
		GROUP BY i.product_id, i.product_name, i.unit
		ORDER BY sum(i.line_total) DESC LIMIT 5`, s.tz, from, to)
	if err != nil {
		return sum, err
	}
	sum.TopProducts = []TopProduct{}
	for rows.Next() {
		var t TopProduct
		if err := rows.Scan(&t.ProductID, &t.Name, &t.Unit, &t.Qty, &t.Revenue); err != nil {
			rows.Close()
			return sum, err
		}
		sum.TopProducts = append(sum.TopProducts, t)
	}
	rows.Close()

	rows, err = s.pool.Query(ctx, `
		SELECT payment_method, sum(total) FROM sales
		WHERE status = 'completed' AND `+inRange+` GROUP BY payment_method`, s.tz, from, to)
	if err != nil {
		return sum, err
	}
	for rows.Next() {
		var m string
		var v int64
		if err := rows.Scan(&m, &v); err != nil {
			rows.Close()
			return sum, err
		}
		sum.ByPayment[m] = v
	}
	rows.Close()

	rows, err = s.pool.Query(ctx, `
		SELECT id, name, unit, stock, min_stock FROM products
		WHERE active AND stock <= min_stock ORDER BY stock - min_stock, name LIMIT 8`)
	if err != nil {
		return sum, err
	}
	sum.LowStock = []LowStockItem{}
	for rows.Next() {
		var l LowStockItem
		if err := rows.Scan(&l.ID, &l.Name, &l.Unit, &l.Stock, &l.MinStock); err != nil {
			rows.Close()
			return sum, err
		}
		sum.LowStock = append(sum.LowStock, l)
	}
	rows.Close()

	err = s.pool.QueryRow(ctx, `
		SELECT count(*) FILTER (WHERE stock <= min_stock), coalesce(sum(stock::bigint * cost_price), 0), count(*)
		FROM products WHERE active`).Scan(&sum.LowStockCount, &sum.InventoryValue, &sum.ActiveProducts)
	return sum, err
}

// Today returns the shop's current local date as YYYY-MM-DD.
func (s *Store) Today(ctx context.Context) (string, error) {
	var d time.Time
	err := s.pool.QueryRow(ctx, `SELECT (now() AT TIME ZONE $1)::date`, s.tz).Scan(&d)
	return d.Format("2006-01-02"), err
}
