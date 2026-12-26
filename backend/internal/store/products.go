package store

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/yantinurhayati21/inventory-kasir/backend/internal/domain"
)

type CategoryRef struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type Product struct {
	ID        int64        `json:"id"`
	SKU       string       `json:"sku"`
	Barcode   string       `json:"barcode"`
	Name      string       `json:"name"`
	Category  *CategoryRef `json:"category"`
	Unit      string       `json:"unit"`
	CostPrice int64        `json:"cost_price"`
	SellPrice int64        `json:"sell_price"`
	Stock     int          `json:"stock"`
	MinStock  int          `json:"min_stock"`
	LowStock  bool         `json:"low_stock"`
	Active    bool         `json:"active"`
	CreatedAt time.Time    `json:"created_at"`
	UpdatedAt time.Time    `json:"updated_at"`
}

const productSelect = `
SELECT p.id, p.sku, coalesce(p.barcode, ''), p.name, c.id, c.name, p.unit, p.cost_price, p.sell_price,
       p.stock, p.min_stock, p.active, p.created_at, p.updated_at
FROM products p LEFT JOIN categories c ON c.id = p.category_id`

func scanProduct(row pgx.Row) (Product, error) {
	var p Product
	var catID *int64
	var catName *string
	err := row.Scan(&p.ID, &p.SKU, &p.Barcode, &p.Name, &catID, &catName, &p.Unit, &p.CostPrice, &p.SellPrice,
		&p.Stock, &p.MinStock, &p.Active, &p.CreatedAt, &p.UpdatedAt)
	if err != nil {
		return Product{}, mapNoRows(err)
	}
	if catID != nil {
		p.Category = &CategoryRef{ID: *catID, Name: *catName}
	}
	p.LowStock = p.Stock <= p.MinStock
	return p, nil
}

func (s *Store) GetProduct(ctx context.Context, id int64) (Product, error) {
	return scanProduct(s.pool.QueryRow(ctx, productSelect+` WHERE p.id = $1`, id))
}

type ProductFilter struct {
	Query      string // name, SKU or barcode
	Barcode    string // exact barcode match (scanner)
	CategoryID *int64
	LowStock   bool
	Active     *bool
	Sort       string // "name" (default), "stock", "updated"
	Page       int
	PageSize   int
}

func (s *Store) ListProducts(ctx context.Context, f ProductFilter) ([]Product, int, error) {
	var where []string
	var args []any
	arg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}
	if q := strings.TrimSpace(f.Query); q != "" {
		esc := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(q)
		p := arg("%" + esc + "%")
		where = append(where, "(p.name ILIKE "+p+" OR p.sku ILIKE "+p+" OR p.barcode ILIKE "+p+")")
	}
	if f.Barcode != "" {
		where = append(where, "p.barcode = "+arg(f.Barcode))
	}
	if f.CategoryID != nil {
		where = append(where, "p.category_id = "+arg(*f.CategoryID))
	}
	if f.LowStock {
		where = append(where, "p.stock <= p.min_stock")
	}
	if f.Active != nil {
		where = append(where, "p.active = "+arg(*f.Active))
	}
	whereSQL := ""
	if len(where) > 0 {
		whereSQL = " WHERE " + strings.Join(where, " AND ")
	}

	var total int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM products p`+whereSQL, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	order := " ORDER BY p.name, p.id"
	switch f.Sort {
	case "stock":
		order = " ORDER BY (p.stock - p.min_stock), p.name"
	case "updated":
		order = " ORDER BY p.updated_at DESC, p.id DESC"
	}
	rows, err := s.pool.Query(ctx,
		productSelect+whereSQL+order+" LIMIT "+arg(f.PageSize)+" OFFSET "+arg((f.Page-1)*f.PageSize), args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []Product{}
	for rows.Next() {
		p, err := scanProduct(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, p)
	}
	return out, total, rows.Err()
}

// productWriteErr turns database constraint errors into messages for the form.
func productWriteErr(err error) error {
	pg := pgErr(err)
	if pg == nil {
		return mapNoRows(err)
	}
	switch {
	case pg.Code == "23505" && strings.Contains(pg.ConstraintName, "sku"):
		return domain.FieldErrors{"sku": "SKU sudah dipakai produk lain"}
	case pg.Code == "23505" && strings.Contains(pg.ConstraintName, "barcode"):
		return domain.FieldErrors{"barcode": "Barcode sudah dipakai produk lain"}
	case pg.Code == "23503":
		return domain.FieldErrors{"category_id": "Kategori tidak ditemukan"}
	}
	return err
}

func (s *Store) CreateProduct(ctx context.Context, in domain.ProductInput) (Product, error) {
	var id int64
	err := s.pool.QueryRow(ctx, `
		INSERT INTO products (sku, barcode, name, category_id, unit, cost_price, sell_price, min_stock, active)
		VALUES ($1, NULLIF($2, ''), $3, $4, $5, $6, $7, $8, $9) RETURNING id`,
		in.SKU, in.Barcode, in.Name, in.CategoryID, in.Unit, in.CostPrice, in.SellPrice, in.MinStock, *in.Active).Scan(&id)
	if err != nil {
		return Product{}, productWriteErr(err)
	}
	return s.GetProduct(ctx, id)
}

// UpdateProduct changes product details. Stock is not editable here: it only
// changes through stock movements, so every change stays in the ledger.
func (s *Store) UpdateProduct(ctx context.Context, id int64, in domain.ProductInput) (Product, error) {
	tag, err := s.pool.Exec(ctx, `
		UPDATE products SET sku = $2, barcode = NULLIF($3, ''), name = $4, category_id = $5, unit = $6,
		       cost_price = $7, sell_price = $8, min_stock = $9, active = $10, updated_at = now()
		WHERE id = $1`,
		id, in.SKU, in.Barcode, in.Name, in.CategoryID, in.Unit, in.CostPrice, in.SellPrice, in.MinStock, *in.Active)
	if err != nil {
		return Product{}, productWriteErr(err)
	}
	if tag.RowsAffected() == 0 {
		return Product{}, ErrNotFound
	}
	return s.GetProduct(ctx, id)
}
