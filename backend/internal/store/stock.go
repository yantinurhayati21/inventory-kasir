package store

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/yantinurhayati21/inventory-kasir/backend/internal/domain"
)

type ProductRef struct {
	ID   int64  `json:"id"`
	SKU  string `json:"sku"`
	Name string `json:"name"`
	Unit string `json:"unit"`
}

type Movement struct {
	ID         int64      `json:"id"`
	Product    ProductRef `json:"product"`
	Type       string     `json:"type"`
	Qty        int        `json:"qty"`
	StockAfter int        `json:"stock_after"`
	UnitCost   *int64     `json:"unit_cost"`
	Note       string     `json:"note"`
	SaleID     *int64     `json:"sale_id"`
	SaleNumber *string    `json:"sale_number"`
	User       UserRef    `json:"user"`
	CreatedAt  time.Time  `json:"created_at"`
}

const movementSelect = `
SELECT m.id, p.id, p.sku, p.name, p.unit, m.type, m.qty, m.stock_after, m.unit_cost, m.note,
       m.sale_id, s.number, u.id, u.name, m.created_at
FROM stock_movements m
JOIN products p ON p.id = m.product_id
JOIN users u ON u.id = m.user_id
LEFT JOIN sales s ON s.id = m.sale_id`

func scanMovement(row pgx.Row) (Movement, error) {
	var m Movement
	err := row.Scan(&m.ID, &m.Product.ID, &m.Product.SKU, &m.Product.Name, &m.Product.Unit, &m.Type, &m.Qty,
		&m.StockAfter, &m.UnitCost, &m.Note, &m.SaleID, &m.SaleNumber, &m.User.ID, &m.User.Name, &m.CreatedAt)
	return m, mapNoRows(err)
}

// AdjustStock records goods received ("in") or a correction ("adjust").
// For goods received with a unit cost, the product's cost price is updated
// to that latest cost.
func (s *Store) AdjustStock(ctx context.Context, in domain.StockInput, userID int64) (Movement, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Movement{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	var stock int
	var unit string
	err = tx.QueryRow(ctx, `SELECT stock, unit FROM products WHERE id = $1 FOR UPDATE`, in.ProductID).Scan(&stock, &unit)
	if err == pgx.ErrNoRows {
		return Movement{}, domain.FieldErrors{"product_id": "Produk tidak ditemukan"}
	}
	if err != nil {
		return Movement{}, err
	}
	after := stock + in.Qty
	if after < 0 {
		return Movement{}, domain.FieldErrors{"qty": fmt.Sprintf("Stok sekarang %d %s, tidak bisa dikurangi %d", stock, unit, -in.Qty)}
	}
	if _, err := tx.Exec(ctx,
		`UPDATE products SET stock = $2, cost_price = coalesce($3, cost_price), updated_at = now() WHERE id = $1`,
		in.ProductID, after, in.UnitCost); err != nil {
		return Movement{}, err
	}
	var id int64
	if err := tx.QueryRow(ctx, `
		INSERT INTO stock_movements (product_id, type, qty, stock_after, unit_cost, note, user_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`,
		in.ProductID, in.Type, in.Qty, after, in.UnitCost, in.Note, userID).Scan(&id); err != nil {
		return Movement{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Movement{}, err
	}
	return scanMovement(s.pool.QueryRow(ctx, movementSelect+` WHERE m.id = $1`, id))
}

type MovementFilter struct {
	ProductID *int64
	Type      string
	Page      int
	PageSize  int
}

func (s *Store) ListMovements(ctx context.Context, f MovementFilter) ([]Movement, int, error) {
	var where []string
	var args []any
	arg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}
	if f.ProductID != nil {
		where = append(where, "m.product_id = "+arg(*f.ProductID))
	}
	if f.Type != "" {
		where = append(where, "m.type = "+arg(f.Type))
	}
	whereSQL := ""
	if len(where) > 0 {
		whereSQL = " WHERE " + strings.Join(where, " AND ")
	}
	var total int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM stock_movements m`+whereSQL, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.pool.Query(ctx, movementSelect+whereSQL+" ORDER BY m.created_at DESC, m.id DESC LIMIT "+
		arg(f.PageSize)+" OFFSET "+arg((f.Page-1)*f.PageSize), args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []Movement{}
	for rows.Next() {
		m, err := scanMovement(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, m)
	}
	return out, total, rows.Err()
}
