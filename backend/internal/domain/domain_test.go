package domain

import (
	"errors"
	"testing"
)

func TestCalcTotalsCash(t *testing.T) {
	lines := []Line{{Qty: 2, UnitPrice: 3500, UnitCost: 2500}, {Qty: 1, UnitPrice: 18000, UnitCost: 15500}}
	got, err := CalcTotals(lines, 1000, PayCash, 50000)
	if err != nil {
		t.Fatal(err)
	}
	want := Totals{Subtotal: 25000, Discount: 1000, Total: 24000, CostTotal: 20500, CashPaid: 50000, Change: 26000}
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestCalcTotalsExactCash(t *testing.T) {
	got, err := CalcTotals([]Line{{Qty: 1, UnitPrice: 5000}}, 0, PayCash, 5000)
	if err != nil || got.Change != 0 {
		t.Fatalf("exact cash: %+v %v", got, err)
	}
}

func TestCalcTotalsCashShort(t *testing.T) {
	_, err := CalcTotals([]Line{{Qty: 3, UnitPrice: 3500}}, 0, PayCash, 10000)
	var fe FieldErrors
	if !errors.As(err, &fe) || fe["cash_paid"] != "Uang kurang Rp 500" {
		t.Fatalf("expected cash_paid error, got %v", err)
	}
}

func TestCalcTotalsNonCashIgnoresCashPaid(t *testing.T) {
	got, err := CalcTotals([]Line{{Qty: 1, UnitPrice: 76000, UnitCost: 68000}}, 0, PayQRIS, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got.CashPaid != 76000 || got.Change != 0 {
		t.Fatalf("QRIS should record the total as paid with no change: %+v", got)
	}
}

func TestCalcTotalsDiscountTooBig(t *testing.T) {
	_, err := CalcTotals([]Line{{Qty: 1, UnitPrice: 5000}}, 6000, PayQRIS, 0)
	var fe FieldErrors
	if !errors.As(err, &fe) || fe["discount"] == "" {
		t.Fatalf("expected discount error, got %v", err)
	}
}

func TestSaleInputNormalizeMergesDuplicates(t *testing.T) {
	in := SaleInput{Items: []SaleItemInput{{3, 1}, {1, 2}, {3, 2}}, PaymentMethod: " CASH "}
	in.Normalize()
	if len(in.Items) != 2 || in.Items[0] != (SaleItemInput{1, 2}) || in.Items[1] != (SaleItemInput{3, 3}) {
		t.Fatalf("unexpected merge: %+v", in.Items)
	}
	if in.PaymentMethod != "cash" {
		t.Fatalf("payment method not normalized: %q", in.PaymentMethod)
	}
}

func TestSaleInputValidate(t *testing.T) {
	cases := []struct {
		name  string
		in    SaleInput
		field string
	}{
		{"empty cart", SaleInput{PaymentMethod: PayCash}, "items"},
		{"zero qty", SaleInput{Items: []SaleItemInput{{1, 0}}, PaymentMethod: PayCash}, "items"},
		{"huge qty", SaleInput{Items: []SaleItemInput{{1, MaxQty + 1}}, PaymentMethod: PayCash}, "items"},
		{"bad method", SaleInput{Items: []SaleItemInput{{1, 1}}, PaymentMethod: "credit"}, "payment_method"},
		{"negative discount", SaleInput{Items: []SaleItemInput{{1, 1}}, PaymentMethod: PayCash, Discount: -1}, "discount"},
		{"valid", SaleInput{Items: []SaleItemInput{{1, 1}}, PaymentMethod: PayQRIS}, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := c.in.Validate()
			if c.field == "" {
				if err != nil {
					t.Fatalf("expected valid, got %v", err)
				}
				return
			}
			var fe FieldErrors
			if !errors.As(err, &fe) || fe[c.field] == "" {
				t.Fatalf("expected error on %s, got %v", c.field, err)
			}
		})
	}
}

func TestProductInputValidate(t *testing.T) {
	valid := ProductInput{SKU: "mnm-001", Name: "Air Mineral 600ml", CostPrice: 2500, SellPrice: 3500}
	valid.Normalize()
	if err := valid.Validate(); err != nil {
		t.Fatalf("expected valid, got %v", err)
	}
	if valid.SKU != "MNM-001" || valid.Unit != "pcs" || valid.Active == nil || !*valid.Active {
		t.Fatalf("normalize: %+v", valid)
	}

	bad := ProductInput{SKU: "a b", Barcode: "12ab", Name: "X", CostPrice: -1, SellPrice: 0, MinStock: -1}
	bad.Normalize()
	var fe FieldErrors
	if !errors.As(bad.Validate(), &fe) {
		t.Fatal("expected FieldErrors")
	}
	for _, f := range []string{"sku", "barcode", "name", "cost_price", "sell_price", "min_stock"} {
		if fe[f] == "" {
			t.Errorf("expected error on %s", f)
		}
	}
}

func TestStockInputValidate(t *testing.T) {
	cases := []struct {
		in    StockInput
		field string
	}{
		{StockInput{ProductID: 1, Type: "in", Qty: 24}, ""},
		{StockInput{ProductID: 1, Type: "in", Qty: -3}, "qty"},
		{StockInput{ProductID: 1, Type: "adjust", Qty: -2, Note: "Kemasan rusak"}, ""},
		{StockInput{ProductID: 1, Type: "adjust", Qty: -2}, "note"},
		{StockInput{ProductID: 1, Type: "adjust", Qty: 0, Note: "x"}, "qty"},
		{StockInput{ProductID: 1, Type: "sale", Qty: 1}, "type"},
	}
	for i, c := range cases {
		c.in.Normalize()
		err := c.in.Validate()
		if c.field == "" && err != nil {
			t.Errorf("case %d: expected valid, got %v", i, err)
		}
		var fe FieldErrors
		if c.field != "" && (!errors.As(err, &fe) || fe[c.field] == "") {
			t.Errorf("case %d: expected error on %s, got %v", i, c.field, err)
		}
	}
}

func TestFormatRupiah(t *testing.T) {
	for in, want := range map[int64]string{0: "0", 500: "500", 1000: "1.000", 1250000: "1.250.000", -26000: "-26.000"} {
		if got := FormatRupiah(in); got != want {
			t.Errorf("FormatRupiah(%d) = %q, want %q", in, got, want)
		}
	}
}
