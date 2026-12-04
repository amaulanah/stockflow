package handler

import (
	"net/http"
	"strconv"

	"stockflow/backend/internal/domain"
)

type productRequest struct {
	SKU      string `json:"sku"`
	Name     string `json:"name"`
	Price    *int   `json:"price"`
	IsActive *bool  `json:"is_active"`
}

type stockRequest struct {
	Type string `json:"type"`
	Qty  int    `json:"qty"`
	Note string `json:"note"`
}

func (h *Handler) listProducts(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	limit, _ := strconv.Atoi(q.Get("limit"))

	res, err := h.svc.ListProducts(r.Context(), domain.ProductFilter{
		Search: q.Get("search"),
		Filter: q.Get("filter"),
		Page:   page,
		Limit:  limit,
	})
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *Handler) createProduct(w http.ResponseWriter, r *http.Request) {
	req, err := decodeJSON[productRequest](r)
	if err != nil {
		writeError(w, http.StatusBadRequest, errorDetail{
			Code:    "INVALID_JSON",
			Message: "invalid request body (price must be an integer)",
		})
		return
	}
	if req.Price == nil {
		writeError(w, http.StatusBadRequest, errorDetail{
			Code:    "VALIDATION_ERROR",
			Message: "price is required",
		})
		return
	}

	active := true
	if req.IsActive != nil {
		active = *req.IsActive
	}

	prod, err := h.svc.CreateProduct(r.Context(), domain.CreateProductParams{
		SKU:      req.SKU,
		Name:     req.Name,
		Price:    *req.Price,
		IsActive: active,
	})
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, prod)
}

func (h *Handler) updateProduct(w http.ResponseWriter, r *http.Request) {
	id, ok := parsePathID(r)
	if !ok {
		writeError(w, http.StatusBadRequest, errorDetail{Code: "INVALID_ID", Message: "invalid product id"})
		return
	}

	req, err := decodeJSON[productRequest](r)
	if err != nil {
		writeError(w, http.StatusBadRequest, errorDetail{
			Code:    "INVALID_JSON",
			Message: "invalid request body (price must be an integer)",
		})
		return
	}
	if req.Price == nil {
		writeError(w, http.StatusBadRequest, errorDetail{
			Code:    "VALIDATION_ERROR",
			Message: "price is required",
		})
		return
	}

	prod, err := h.svc.UpdateProduct(r.Context(), id, domain.UpdateProductParams{
		SKU:      req.SKU,
		Name:     req.Name,
		Price:    *req.Price,
		IsActive: req.IsActive,
	})
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, prod)
}

func (h *Handler) deleteProduct(w http.ResponseWriter, r *http.Request) {
	id, ok := parsePathID(r)
	if !ok {
		writeError(w, http.StatusBadRequest, errorDetail{Code: "INVALID_ID", Message: "invalid product id"})
		return
	}

	if err := h.svc.DeleteProduct(r.Context(), id); err != nil {
		writeServiceError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) adjustStock(w http.ResponseWriter, r *http.Request) {
	id, ok := parsePathID(r)
	if !ok {
		writeError(w, http.StatusBadRequest, errorDetail{Code: "INVALID_ID", Message: "invalid product id"})
		return
	}

	req, err := decodeJSON[stockRequest](r)
	if err != nil {
		writeError(w, http.StatusBadRequest, errorDetail{Code: "INVALID_JSON", Message: "invalid request body"})
		return
	}

	res, err := h.svc.AdjustStock(r.Context(), id, domain.StockAdjustmentParams{
		Type: req.Type,
		Qty:  req.Qty,
		Note: req.Note,
	})
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *Handler) listMovements(w http.ResponseWriter, r *http.Request) {
	id, ok := parsePathID(r)
	if !ok {
		writeError(w, http.StatusBadRequest, errorDetail{Code: "INVALID_ID", Message: "invalid product id"})
		return
	}

	movements, err := h.svc.ListMovements(r.Context(), id)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": movements})
}
