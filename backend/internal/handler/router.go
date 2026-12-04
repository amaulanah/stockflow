package handler

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/jackc/pgx/v5/pgxpool"

	"stockflow/backend/internal/domain"
	"stockflow/backend/internal/service"
)

type Handler struct {
	svc  *service.Service
	pool *pgxpool.Pool
}

func New(svc *service.Service, pool *pgxpool.Pool) *Handler {
	return &Handler{svc: svc, pool: pool}
}

func (h *Handler) Routes() http.Handler {
	r := chi.NewRouter()

	r.Use(middleware.RequestID)
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   []string{"http://localhost:5173", "http://127.0.0.1:5173", "*"},
		AllowedMethods:   []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type"},
		AllowCredentials: false,
		MaxAge:           300,
	}))

	r.Route("/api", func(r chi.Router) {
		r.Get("/health", h.health)

		r.Route("/products", func(r chi.Router) {
			r.Get("/", h.listProducts)
			r.Post("/", h.createProduct)
			r.Put("/{id}", h.updateProduct)
			r.Delete("/{id}", h.deleteProduct)
			r.Post("/{id}/stock", h.adjustStock)
			r.Get("/{id}/movements", h.listMovements)
		})

		r.Route("/orders", func(r chi.Router) {
			r.Get("/", h.listOrders)
			r.Post("/", h.createOrder)
			r.Get("/{id}", h.getOrder)
			r.Post("/{id}/cancel", h.cancelOrder)
		})
	})

	return r
}

func (h *Handler) health(w http.ResponseWriter, r *http.Request) {
	if err := h.pool.Ping(r.Context()); err != nil {
		writeError(w, http.StatusServiceUnavailable, errorDetail{
			Code:    "DB_UNAVAILABLE",
			Message: "database unreachable",
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

type errorDetail struct {
	Code      string `json:"code"`
	Message   string `json:"message,omitempty"`
	SKU       string `json:"sku,omitempty"`
	Available *int   `json:"available,omitempty"`
}

type errorEnvelope struct {
	Error errorDetail `json:"error"`
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, detail errorDetail) {
	writeJSON(w, status, errorEnvelope{Error: detail})
}

func decodeJSON[T any](r *http.Request) (T, error) {
	var body T
	err := json.NewDecoder(r.Body).Decode(&body)
	return body, err
}

func parsePathID(r *http.Request) (int, bool) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	return id, err == nil && id > 0
}

func writeServiceError(w http.ResponseWriter, err error) {
	var valErr *domain.ValidationError
	if errors.As(err, &valErr) {
		writeError(w, http.StatusBadRequest, errorDetail{
			Code:    "VALIDATION_ERROR",
			Message: valErr.Message,
		})
		return
	}

	var stockErr *domain.InsufficientStockError
	if errors.As(err, &stockErr) {
		avail := stockErr.Available
		writeError(w, http.StatusConflict, errorDetail{
			Code:      "INSUFFICIENT_STOCK",
			SKU:       stockErr.SKU,
			Available: &avail,
		})
		return
	}

	switch {
	case errors.Is(err, domain.ErrNotFound):
		writeError(w, http.StatusNotFound, errorDetail{
			Code:    "NOT_FOUND",
			Message: err.Error(),
		})
	case errors.Is(err, domain.ErrDuplicateSKU):
		writeError(w, http.StatusConflict, errorDetail{
			Code:    "DUPLICATE_SKU",
			Message: err.Error(),
		})
	case errors.Is(err, domain.ErrProductHasHistory):
		writeError(w, http.StatusConflict, errorDetail{
			Code: "PRODUCT_HAS_HISTORY",
		})
	case errors.Is(err, domain.ErrOrderAlreadyCancelled):
		writeError(w, http.StatusConflict, errorDetail{
			Code:    "ORDER_ALREADY_CANCELLED",
			Message: err.Error(),
		})
	default:
		log.Printf("unhandled error: %v", err)
		writeError(w, http.StatusInternalServerError, errorDetail{
			Code:    "INTERNAL_ERROR",
			Message: "unexpected server error",
		})
	}
}
