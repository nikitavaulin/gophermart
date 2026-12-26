package orders

import (
	"errors"
	"net/http"

	"github.com/nikitavaulin/gophermart/internal/apperrors"
	"github.com/nikitavaulin/gophermart/internal/httpserver"
)

// Upload receives an order number from the authenticated user.
func (h *OrdersTransportHTTP) Upload(w http.ResponseWriter, r *http.Request) {
	userID, ok := httpserver.UserIDFromContext(r.Context())
	if !ok {
		http.Error(w, http.StatusText(http.StatusUnauthorized), http.StatusUnauthorized)
		return
	}

	if !httpserver.IsTextPlainContentType(r.Header.Get("Content-Type")) {
		http.Error(w, "invalid content type", http.StatusBadRequest)
		return
	}
	number, err := httpserver.ParseRequestBodyText(w, r, httpserver.MaxRequestBodyBytes)
	if err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}

	created, err := h.ordersService.Upload(r.Context(), userID, number)
	switch {
	case errors.Is(err, apperrors.ErrInvalidOrderNumber):
		http.Error(w, "invalid order number", http.StatusUnprocessableEntity)
	case errors.Is(err, apperrors.ErrOrderTaken):
		http.Error(w, "order already uploaded by another user", http.StatusConflict)
	case err != nil:
		httpserver.InternalError(w, h.log, "upload order", err)
	case created:
		w.WriteHeader(http.StatusAccepted)
	default:
		w.WriteHeader(http.StatusOK)
	}
}
