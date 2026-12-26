package api

import (
	"errors"
	"net/http"
	"net/mail"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/yantinurhayati21/inventory-kasir/backend/internal/auth"
	"github.com/yantinurhayati21/inventory-kasir/backend/internal/domain"
	"github.com/yantinurhayati21/inventory-kasir/backend/internal/store"
)

// ---------- auth & users ----------

var dummyHash, _ = auth.HashPassword("not-a-real-password")

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := decode(w, r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	u, err := s.store.UserByEmail(r.Context(), strings.TrimSpace(in.Email))
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		s.fail(w, r, err)
		return
	}
	hash := dummyHash // same work whether or not the email exists
	if err == nil {
		hash = u.PasswordHash
	}
	if !auth.CheckPassword(hash, in.Password) || err != nil {
		s.fail(w, r, errUnauthorized("Email atau kata sandi salah"))
		return
	}
	if !u.Active {
		s.fail(w, r, errUnauthorized("Akun ini sudah dinonaktifkan pemilik toko"))
		return
	}
	tok, exp, err := s.tokens.Issue(auth.Claims{UserID: u.ID, Name: u.Name, Role: u.Role})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"token": tok, "expires_at": exp, "user": u})
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, currentUser(r))
}

func (s *Server) listUsers(w http.ResponseWriter, r *http.Request) {
	users, err := s.store.ListUsers(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, users)
}

// createUser lets the owner add a cashier (or another owner).
func (s *Server) createUser(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name     string `json:"name"`
		Email    string `json:"email"`
		Password string `json:"password"`
		Role     string `json:"role"`
	}
	if err := decode(w, r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	if in.Role == "" {
		in.Role = domain.RoleCashier
	}
	errs := domain.FieldErrors{}
	if n := utf8.RuneCountInString(in.Name); n < 2 || n > 80 {
		errs["name"] = "Nama 2-80 karakter"
	}
	if a, err := mail.ParseAddress(in.Email); err != nil || a.Address != in.Email {
		errs["email"] = "Email tidak valid"
	}
	if len(in.Password) < 8 || len(in.Password) > 72 {
		errs["password"] = "Kata sandi 8-72 karakter"
	}
	if in.Role != domain.RoleCashier && in.Role != domain.RoleOwner {
		errs["role"] = "Peran tidak valid"
	}
	if len(errs) > 0 {
		s.fail(w, r, errs)
		return
	}
	hash, err := auth.HashPassword(in.Password)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	u, err := s.store.CreateUser(r.Context(), in.Name, in.Email, hash, in.Role)
	if errors.Is(err, store.ErrConflict) {
		s.fail(w, r, domain.FieldErrors{"email": "Email sudah terdaftar"})
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, u)
}

func (s *Server) updateUser(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	var in struct {
		Active *bool `json:"active"`
	}
	if err := decode(w, r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if in.Active == nil {
		s.fail(w, r, domain.FieldErrors{"active": "Wajib diisi"})
		return
	}
	if id == currentUser(r).ID && !*in.Active {
		s.fail(w, r, domain.FieldErrors{"active": "Kamu tidak bisa menonaktifkan akunmu sendiri"})
		return
	}
	u, err := s.store.SetUserActive(r.Context(), id, *in.Active)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, u)
}

// ---------- categories & products ----------

func (s *Server) listCategories(w http.ResponseWriter, r *http.Request) {
	cs, err := s.store.ListCategories(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, cs)
}

func (s *Server) createCategory(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name string `json:"name"`
	}
	if err := decode(w, r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	in.Name = strings.Join(strings.Fields(in.Name), " ")
	if n := utf8.RuneCountInString(in.Name); n < 2 || n > 50 {
		s.fail(w, r, domain.FieldErrors{"name": "Nama kategori 2-50 karakter"})
		return
	}
	c, err := s.store.CreateCategory(r.Context(), in.Name)
	if errors.Is(err, store.ErrConflict) {
		s.fail(w, r, domain.FieldErrors{"name": "Kategori sudah ada"})
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, c)
}

// listProducts: ?q=&barcode=&category_id=&low_stock=1&active=true|false|all&sort=&page=
// Cashiers only ever see active products.
func (s *Server) listProducts(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	pg, size, err := paging(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	f := store.ProductFilter{Query: q.Get("q"), Barcode: strings.TrimSpace(q.Get("barcode")), LowStock: q.Get("low_stock") == "1",
		Sort: q.Get("sort"), Page: pg, PageSize: size}
	if f.CategoryID, err = optionalID(r, "category_id"); err != nil {
		s.fail(w, r, err)
		return
	}
	if f.Sort != "" && !slices.Contains([]string{"name", "stock", "updated"}, f.Sort) {
		s.fail(w, r, errBadRequest("sort tidak valid"))
		return
	}
	active := true
	switch q.Get("active") {
	case "", "true":
		f.Active = &active
	case "false":
		inactive := false
		f.Active = &inactive
	case "all":
	default:
		s.fail(w, r, errBadRequest("active tidak valid"))
		return
	}
	if currentUser(r).Role != domain.RoleOwner {
		f.Active = &active
	}
	items, total, err := s.store.ListProducts(r.Context(), f)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if currentUser(r).Role != domain.RoleOwner {
		for i := range items {
			items[i].CostPrice = 0 // cashiers don't need to see purchase prices
		}
	}
	writeJSON(w, http.StatusOK, page[store.Product]{Items: items, Total: total, Page: pg, PageSize: size})
}

func (s *Server) getProduct(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	p, err := s.store.GetProduct(r.Context(), id)
	if err == nil && currentUser(r).Role != domain.RoleOwner {
		if !p.Active {
			err = store.ErrNotFound
		}
		p.CostPrice = 0
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) createProduct(w http.ResponseWriter, r *http.Request) {
	var in domain.ProductInput
	if err := decode(w, r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	in.Normalize()
	if err := in.Validate(); err != nil {
		s.fail(w, r, err)
		return
	}
	p, err := s.store.CreateProduct(r.Context(), in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, p)
}

func (s *Server) updateProduct(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	var in domain.ProductInput
	if err := decode(w, r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	in.Normalize()
	if err := in.Validate(); err != nil {
		s.fail(w, r, err)
		return
	}
	p, err := s.store.UpdateProduct(r.Context(), id, in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

// ---------- stock ----------

func (s *Server) listMovements(w http.ResponseWriter, r *http.Request) {
	pg, size, err := paging(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	f := store.MovementFilter{Type: r.URL.Query().Get("type"), Page: pg, PageSize: size}
	if f.Type != "" && !slices.Contains([]string{"in", "adjust", "sale", "void"}, f.Type) {
		s.fail(w, r, errBadRequest("type tidak valid"))
		return
	}
	if f.ProductID, err = optionalID(r, "product_id"); err != nil {
		s.fail(w, r, err)
		return
	}
	items, total, err := s.store.ListMovements(r.Context(), f)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, page[store.Movement]{Items: items, Total: total, Page: pg, PageSize: size})
}

func (s *Server) adjustStock(w http.ResponseWriter, r *http.Request) {
	var in domain.StockInput
	if err := decode(w, r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	in.Normalize()
	if err := in.Validate(); err != nil {
		s.fail(w, r, err)
		return
	}
	m, err := s.store.AdjustStock(r.Context(), in, currentUser(r).ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, m)
}

// ---------- sales ----------

func (s *Server) checkout(w http.ResponseWriter, r *http.Request) {
	var in domain.SaleInput
	if err := decode(w, r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	in.Normalize()
	if err := in.Validate(); err != nil {
		s.fail(w, r, err)
		return
	}
	sale, err := s.store.Checkout(r.Context(), in, currentUser(r).ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, sale)
}

func validDate(v string) bool {
	_, err := time.Parse("2006-01-02", v)
	return err == nil
}

// listSales: ?from=YYYY-MM-DD&to=&status=completed|void&cashier_id=&q=&page=
func (s *Server) listSales(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	pg, size, err := paging(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	f := store.SaleFilter{From: q.Get("from"), To: q.Get("to"), Status: q.Get("status"), Query: q.Get("q"), Page: pg, PageSize: size}
	if (f.From != "" && !validDate(f.From)) || (f.To != "" && !validDate(f.To)) {
		s.fail(w, r, errBadRequest("Tanggal harus berformat YYYY-MM-DD"))
		return
	}
	if f.Status != "" && f.Status != "completed" && f.Status != "void" {
		s.fail(w, r, errBadRequest("status tidak valid"))
		return
	}
	if f.CashierID, err = optionalID(r, "cashier_id"); err != nil {
		s.fail(w, r, err)
		return
	}
	if u := currentUser(r); u.Role != domain.RoleOwner {
		f.CashierID = &u.ID
	}
	list, err := s.store.ListSales(r.Context(), f)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) getSale(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	var only *int64
	if u := currentUser(r); u.Role != domain.RoleOwner {
		only = &u.ID
	}
	sale, err := s.store.GetSale(r.Context(), id, only)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, sale)
}

func (s *Server) voidSale(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	var in struct {
		Reason string `json:"reason"`
	}
	if err := decode(w, r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	in.Reason = strings.TrimSpace(in.Reason)
	if n := utf8.RuneCountInString(in.Reason); n < 3 || n > 200 {
		s.fail(w, r, domain.FieldErrors{"reason": "Tulis alasan pembatalan (3-200 karakter)"})
		return
	}
	sale, err := s.store.VoidSale(r.Context(), id, currentUser(r).ID, in.Reason)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, sale)
}

// ---------- reports ----------

// summary: ?from=YYYY-MM-DD&to=YYYY-MM-DD (default: last 7 days including today)
func (s *Server) summary(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	from, to := q.Get("from"), q.Get("to")
	if to == "" {
		today, err := s.store.Today(r.Context())
		if err != nil {
			s.fail(w, r, err)
			return
		}
		to = today
	}
	toDate, err := time.Parse("2006-01-02", to)
	if err != nil {
		s.fail(w, r, errBadRequest("to harus berformat YYYY-MM-DD"))
		return
	}
	if from == "" {
		from = toDate.AddDate(0, 0, -6).Format("2006-01-02")
	}
	fromDate, err := time.Parse("2006-01-02", from)
	if err != nil {
		s.fail(w, r, errBadRequest("from harus berformat YYYY-MM-DD"))
		return
	}
	if fromDate.After(toDate) {
		s.fail(w, r, errBadRequest("from tidak boleh setelah to"))
		return
	}
	if toDate.Sub(fromDate) > 366*24*time.Hour {
		s.fail(w, r, errBadRequest("Rentang maksimal 1 tahun"))
		return
	}
	sum, err := s.store.Summary(r.Context(), from, to)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, sum)
}
