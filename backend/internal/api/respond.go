package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/yantinurhayati21/inventory-kasir/backend/internal/domain"
	"github.com/yantinurhayati21/inventory-kasir/backend/internal/store"
)

// Every error response has the same shape:
// {"error": {"code": "...", "message": "...", "fields"?: {...}, "items"?: [...]}}
type httpError struct {
	status  int
	code    string
	message string
}

func (e *httpError) Error() string { return e.message }

func errBadRequest(msg string) error { return &httpError{http.StatusBadRequest, "bad_request", msg} }
func errUnauthorized(msg string) error {
	return &httpError{http.StatusUnauthorized, "unauthorized", msg}
}
func errForbidden() error {
	return &httpError{http.StatusForbidden, "forbidden", "Hanya pemilik toko yang bisa melakukan ini"}
}

type errorBody struct {
	Code    string             `json:"code"`
	Message string             `json:"message"`
	Fields  map[string]string  `json:"fields,omitempty"`
	Items   []domain.ShortItem `json:"items,omitempty"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if v != nil {
		_ = json.NewEncoder(w).Encode(v)
	}
}

func (s *Server) fail(w http.ResponseWriter, r *http.Request, err error) {
	var he *httpError
	var fe domain.FieldErrors
	var short *domain.StockShortage
	var body errorBody
	status := http.StatusInternalServerError

	switch {
	case errors.As(err, &he):
		status, body = he.status, errorBody{Code: he.code, Message: he.message}
	case errors.As(err, &fe):
		status, body = http.StatusUnprocessableEntity, errorBody{Code: "validation_failed", Message: "Periksa lagi isian yang ditandai", Fields: fe}
	case errors.As(err, &short):
		status, body = http.StatusConflict, errorBody{Code: "insufficient_stock", Message: short.Error(), Items: short.Items}
	case errors.Is(err, store.ErrNotFound):
		status, body = http.StatusNotFound, errorBody{Code: "not_found", Message: "Data tidak ditemukan"}
	case errors.Is(err, store.ErrConflict):
		status, body = http.StatusConflict, errorBody{Code: "conflict", Message: "Data sudah ada"}
	default:
		s.log.Error("request failed", "method", r.Method, "path", r.URL.Path, "err", err)
		body = errorBody{Code: "internal", Message: "Terjadi kesalahan di server"}
	}
	writeJSON(w, status, map[string]errorBody{"error": body})
}

func decode(w http.ResponseWriter, r *http.Request, dst any) error {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		if errors.Is(err, io.EOF) {
			return errBadRequest("Request body kosong")
		}
		return errBadRequest("JSON tidak valid: " + err.Error())
	}
	return nil
}

func pathID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, store.ErrNotFound
	}
	return id, nil
}

// paging reads page and page_size (default 20, max 100).
func paging(r *http.Request) (page, size int, err error) {
	page, size = 1, 20
	q := r.URL.Query()
	if v := q.Get("page"); v != "" {
		if page, err = strconv.Atoi(v); err != nil || page < 1 {
			return 0, 0, errBadRequest("page tidak valid")
		}
	}
	if v := q.Get("page_size"); v != "" {
		if size, err = strconv.Atoi(v); err != nil || size < 1 || size > 100 {
			return 0, 0, errBadRequest("page_size harus 1-100")
		}
	}
	return page, size, nil
}

func optionalID(r *http.Request, name string) (*int64, error) {
	v := r.URL.Query().Get(name)
	if v == "" {
		return nil, nil
	}
	id, err := strconv.ParseInt(v, 10, 64)
	if err != nil || id <= 0 {
		return nil, errBadRequest(name + " tidak valid")
	}
	return &id, nil
}

type page[T any] struct {
	Items    []T `json:"items"`
	Total    int `json:"total"`
	Page     int `json:"page"`
	PageSize int `json:"page_size"`
}
