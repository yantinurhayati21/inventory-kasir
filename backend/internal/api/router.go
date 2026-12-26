// Package api wires HTTP routes to the store.
package api

import (
	"context"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/yantinurhayati21/inventory-kasir/backend/internal/auth"
	"github.com/yantinurhayati21/inventory-kasir/backend/internal/domain"
	"github.com/yantinurhayati21/inventory-kasir/backend/internal/store"
)

type Deps struct {
	Store       *store.Store
	Tokens      *auth.TokenManager
	Logger      *slog.Logger
	CORSOrigins []string
}

type Server struct {
	store  *store.Store
	tokens *auth.TokenManager
	log    *slog.Logger
}

func NewRouter(d Deps) http.Handler {
	s := &Server{store: d.Store, tokens: d.Tokens, log: d.Logger}
	r := chi.NewRouter()
	r.Use(middleware.RequestID, middleware.RealIP, s.logRequests, middleware.Recoverer, cors(d.CORSOrigins))

	r.Route("/api", func(r chi.Router) {
		r.Get("/health", s.health)
		r.Post("/auth/login", s.login)

		r.Group(func(r chi.Router) {
			r.Use(s.requireAuth)

			// Owner and cashier
			r.Get("/auth/me", s.me)
			r.Get("/categories", s.listCategories)
			r.Get("/products", s.listProducts)
			r.Get("/products/{id}", s.getProduct)
			r.Post("/sales", s.checkout)
			r.Get("/sales", s.listSales) // cashiers only see their own
			r.Get("/sales/{id}", s.getSale)

			// Owner only
			r.Group(func(r chi.Router) {
				r.Use(requireRole(domain.RoleOwner, s))
				r.Get("/users", s.listUsers)
				r.Post("/users", s.createUser)
				r.Patch("/users/{id}", s.updateUser)
				r.Post("/categories", s.createCategory)
				r.Post("/products", s.createProduct)
				r.Put("/products/{id}", s.updateProduct)
				r.Get("/stock/movements", s.listMovements)
				r.Post("/stock/movements", s.adjustStock)
				r.Post("/sales/{id}/void", s.voidSale)
				r.Get("/reports/summary", s.summary)
			})
		})
	})
	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusNotFound, map[string]errorBody{"error": {Code: "not_found", Message: "Route not found"}})
	})
	return r
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.store.Pool().Ping(ctx); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "degraded", "database": "down"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "database": "up"})
}

type ctxKey struct{}

// requireAuth verifies the token and re-reads the user on every request, so
// a cashier who is deactivated or changes role loses access immediately.
func (s *Server) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || raw == "" {
			s.fail(w, r, errUnauthorized("Silakan masuk terlebih dahulu"))
			return
		}
		claims, err := s.tokens.Parse(raw)
		if err != nil {
			s.fail(w, r, errUnauthorized("Sesi habis, silakan masuk lagi"))
			return
		}
		u, err := s.store.UserByID(r.Context(), claims.UserID)
		if err != nil || !u.Active {
			s.fail(w, r, errUnauthorized("Akun tidak aktif"))
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, u)))
	})
}

func currentUser(r *http.Request) store.User {
	u, _ := r.Context().Value(ctxKey{}).(store.User)
	return u
}

func requireRole(role string, s *Server) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if currentUser(r).Role != role {
				s.fail(w, r, errForbidden())
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func (s *Server) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
		next.ServeHTTP(ww, r)
		s.log.Info("http", "method", r.Method, "path", r.URL.Path, "status", ww.Status(),
			"duration_ms", time.Since(start).Milliseconds())
	})
}

func cors(origins []string) func(http.Handler) http.Handler {
	allowAll := slices.Contains(origins, "*")
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")
			if origin != "" && (allowAll || slices.Contains(origins, origin)) {
				h := w.Header()
				h.Set("Access-Control-Allow-Origin", origin)
				h.Add("Vary", "Origin")
				h.Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
				h.Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
				h.Set("Access-Control-Max-Age", "600")
			}
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
