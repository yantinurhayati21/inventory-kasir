// Package domain holds StokKasir's business rules: product and sale
// validation and the checkout arithmetic. It has no database or HTTP code.
package domain

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"
)

const (
	RoleOwner   = "owner"
	RoleCashier = "cashier"

	PayCash     = "cash"
	PayQRIS     = "qris"
	PayTransfer = "transfer"

	MaxMoney = 1_000_000_000_000 // Rp 1 trillion: a sanity limit, not a business rule
	MaxQty   = 9_999
)

var PaymentMethods = []string{PayCash, PayQRIS, PayTransfer}

// FieldErrors maps a field name to a message shown next to that input.
// The API returns it as HTTP 422.
type FieldErrors map[string]string

func (f FieldErrors) Error() string {
	keys := make([]string, 0, len(f))
	for k := range f {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+": "+f[k])
	}
	return "validation failed: " + strings.Join(parts, "; ")
}

func (f FieldErrors) OrNil() error {
	if len(f) == 0 {
		return nil
	}
	return f
}

// ---------- products ----------

var skuRe = regexp.MustCompile(`^[A-Z0-9][A-Z0-9-]{1,23}$`)
var barcodeRe = regexp.MustCompile(`^[0-9]{6,14}$`)

type ProductInput struct {
	SKU        string `json:"sku"`
	Barcode    string `json:"barcode"`
	Name       string `json:"name"`
	CategoryID *int64 `json:"category_id"`
	Unit       string `json:"unit"`
	CostPrice  int64  `json:"cost_price"`
	SellPrice  int64  `json:"sell_price"`
	MinStock   int    `json:"min_stock"`
	Active     *bool  `json:"active"`
}

func (in *ProductInput) Normalize() {
	in.SKU = strings.ToUpper(strings.TrimSpace(in.SKU))
	in.Barcode = strings.TrimSpace(in.Barcode)
	in.Name = strings.Join(strings.Fields(in.Name), " ")
	in.Unit = strings.ToLower(strings.TrimSpace(in.Unit))
	if in.Unit == "" {
		in.Unit = "pcs"
	}
	if in.Active == nil {
		t := true
		in.Active = &t
	}
}

func (in ProductInput) Validate() error {
	errs := FieldErrors{}
	if !skuRe.MatchString(in.SKU) {
		errs["sku"] = "2-24 huruf besar, angka atau tanda minus (contoh: MNM-001)"
	}
	if in.Barcode != "" && !barcodeRe.MatchString(in.Barcode) {
		errs["barcode"] = "Barcode harus 6-14 digit angka"
	}
	if n := utf8.RuneCountInString(in.Name); n < 2 || n > 100 {
		errs["name"] = "Nama produk 2-100 karakter"
	}
	if n := utf8.RuneCountInString(in.Unit); n > 20 {
		errs["unit"] = "Satuan maksimal 20 karakter"
	}
	if in.CostPrice < 0 || in.CostPrice > MaxMoney {
		errs["cost_price"] = "Harga modal tidak valid"
	}
	if in.SellPrice <= 0 || in.SellPrice > MaxMoney {
		errs["sell_price"] = "Harga jual harus lebih dari 0"
	}
	if in.MinStock < 0 || in.MinStock > 1_000_000 {
		errs["min_stock"] = "Stok minimum tidak valid"
	}
	if in.CategoryID != nil && *in.CategoryID <= 0 {
		errs["category_id"] = "Kategori tidak ditemukan"
	}
	return errs.OrNil()
}

// ---------- stock ----------

type StockInput struct {
	ProductID int64  `json:"product_id"`
	Type      string `json:"type"` // "in" (goods received) or "adjust" (stock opname, damaged...)
	Qty       int    `json:"qty"`  // positive for "in"; signed for "adjust"
	UnitCost  *int64 `json:"unit_cost"`
	Note      string `json:"note"`
}

func (in *StockInput) Normalize() {
	in.Type = strings.ToLower(strings.TrimSpace(in.Type))
	in.Note = strings.TrimSpace(in.Note)
}

func (in StockInput) Validate() error {
	errs := FieldErrors{}
	if in.ProductID <= 0 {
		errs["product_id"] = "Pilih produk"
	}
	switch in.Type {
	case "in":
		if in.Qty <= 0 || in.Qty > 100_000 {
			errs["qty"] = "Jumlah barang masuk harus 1-100.000"
		}
		if in.UnitCost != nil && (*in.UnitCost < 0 || *in.UnitCost > MaxMoney) {
			errs["unit_cost"] = "Harga modal tidak valid"
		}
	case "adjust":
		if in.Qty == 0 || in.Qty < -100_000 || in.Qty > 100_000 {
			errs["qty"] = "Isi selisih stok, contoh -2 untuk barang rusak"
		}
		if in.Note == "" {
			errs["note"] = "Tulis alasan penyesuaian stok"
		}
		if in.UnitCost != nil {
			errs["unit_cost"] = "Harga modal hanya untuk barang masuk"
		}
	default:
		errs["type"] = "Pilih barang masuk atau penyesuaian"
	}
	if utf8.RuneCountInString(in.Note) > 200 {
		errs["note"] = "Catatan maksimal 200 karakter"
	}
	return errs.OrNil()
}

// ---------- sales ----------

type SaleItemInput struct {
	ProductID int64 `json:"product_id"`
	Qty       int   `json:"qty"`
}

type SaleInput struct {
	Items         []SaleItemInput `json:"items"`
	Discount      int64           `json:"discount"`
	PaymentMethod string          `json:"payment_method"`
	CashPaid      int64           `json:"cash_paid"`
}

// Normalize merges repeated products into one line, e.g. two scans of the
// same barcode become qty 2, and sorts by product id.
func (in *SaleInput) Normalize() {
	in.PaymentMethod = strings.ToLower(strings.TrimSpace(in.PaymentMethod))
	merged := map[int64]int{}
	for _, it := range in.Items {
		merged[it.ProductID] += it.Qty
	}
	items := make([]SaleItemInput, 0, len(merged))
	for id, q := range merged {
		items = append(items, SaleItemInput{ProductID: id, Qty: q})
	}
	// A fixed order also matters for locking: checkout locks product rows in
	// id order, so two carts can never wait on each other (no deadlock).
	slices.SortFunc(items, func(a, b SaleItemInput) int { return cmp.Compare(a.ProductID, b.ProductID) })
	in.Items = items
}

func (in SaleInput) Validate() error {
	errs := FieldErrors{}
	if len(in.Items) == 0 {
		errs["items"] = "Keranjang masih kosong"
	} else if len(in.Items) > 100 {
		errs["items"] = "Maksimal 100 jenis barang per transaksi"
	}
	for _, it := range in.Items {
		if it.ProductID <= 0 || it.Qty <= 0 || it.Qty > MaxQty {
			errs["items"] = fmt.Sprintf("Jumlah barang harus 1-%d", MaxQty)
			break
		}
	}
	if in.Discount < 0 || in.Discount > MaxMoney {
		errs["discount"] = "Diskon tidak valid"
	}
	if !slices.Contains(PaymentMethods, in.PaymentMethod) {
		errs["payment_method"] = "Pilih metode pembayaran"
	}
	if in.CashPaid < 0 || in.CashPaid > MaxMoney {
		errs["cash_paid"] = "Jumlah uang tidak valid"
	}
	return errs.OrNil()
}

// Line is one priced cart line, with prices read from the database
// (never trusted from the browser).
type Line struct {
	Qty       int
	UnitPrice int64
	UnitCost  int64
}

type Totals struct {
	Subtotal  int64
	Discount  int64
	Total     int64
	CostTotal int64
	CashPaid  int64
	Change    int64
}

// CalcTotals does the checkout arithmetic. For cash the customer must pay at
// least the total and gets change; for QRIS/transfer the amount paid is the total.
func CalcTotals(lines []Line, discount int64, method string, cashPaid int64) (Totals, error) {
	var t Totals
	for _, l := range lines {
		t.Subtotal += int64(l.Qty) * l.UnitPrice
		t.CostTotal += int64(l.Qty) * l.UnitCost
	}
	if discount > t.Subtotal {
		return t, FieldErrors{"discount": "Diskon tidak boleh lebih besar dari subtotal"}
	}
	t.Discount = discount
	t.Total = t.Subtotal - discount
	if method == PayCash {
		if cashPaid < t.Total {
			return t, FieldErrors{"cash_paid": fmt.Sprintf("Uang kurang Rp %s", FormatRupiah(t.Total-cashPaid))}
		}
		t.CashPaid = cashPaid
		t.Change = cashPaid - t.Total
	} else {
		t.CashPaid = t.Total
	}
	return t, nil
}

// StockShortage is returned when a cart asks for more than is in stock.
type StockShortage struct {
	Items []ShortItem
}

type ShortItem struct {
	ProductID int64  `json:"product_id"`
	Name      string `json:"name"`
	Requested int    `json:"requested"`
	Available int    `json:"available"`
}

func (s *StockShortage) Error() string {
	parts := make([]string, 0, len(s.Items))
	for _, it := range s.Items {
		parts = append(parts, fmt.Sprintf("%s (sisa %d)", it.Name, it.Available))
	}
	return "Stok tidak cukup: " + strings.Join(parts, ", ")
}

// FormatRupiah formats 1250000 as "1.250.000".
func FormatRupiah(v int64) string {
	neg := v < 0
	if neg {
		v = -v
	}
	s := fmt.Sprintf("%d", v)
	var b strings.Builder
	for i, r := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteRune(r)
	}
	if neg {
		return "-" + b.String()
	}
	return b.String()
}
