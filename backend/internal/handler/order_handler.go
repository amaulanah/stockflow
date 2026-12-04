package handler

import (
	"net/http"

	"stockflow/backend/internal/domain"
)

func (h *Handler) listOrders(w http.ResponseWriter, r *http.Request) {
	orders, err := h.svc.ListOrders(r.Context())
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": orders})
}

func (h *Handler) createOrder(w http.ResponseWriter, r *http.Request) {
	req, err := decodeJSON[domain.CreateOrderParams](r)
	if err != nil {
		writeError(w, http.StatusBadRequest, errorDetail{Code: "INVALID_JSON", Message: "invalid request body"})
		return
	}

	order, err := h.svc.CreateOrder(r.Context(), req)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, order)
}

func (h *Handler) getOrder(w http.ResponseWriter, r *http.Request) {
	id, ok := parsePathID(r)
	if !ok {
		writeError(w, http.StatusBadRequest, errorDetail{Code: "INVALID_ID", Message: "invalid order id"})
		return
	}

	order, err := h.svc.GetOrder(r.Context(), id)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, order)
}

func (h *Handler) cancelOrder(w http.ResponseWriter, r *http.Request) {
	id, ok := parsePathID(r)
	if !ok {
		writeError(w, http.StatusBadRequest, errorDetail{Code: "INVALID_ID", Message: "invalid order id"})
		return
	}

	order, err := h.svc.CancelOrder(r.Context(), id)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, order)
}
