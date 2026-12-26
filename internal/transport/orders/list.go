package orders

import (
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/nikitavaulin/gophermart/internal/httpserver"
	"github.com/nikitavaulin/gophermart/internal/models"
)

type orderResponse struct {
	Number     string             `json:"number"`
	Status     models.OrderStatus `json:"status"`
	Accrual    accrualResponse    `json:"accrual,omitzero"`
	UploadedAt time.Time          `json:"uploaded_at"`
}

type accrualResponse struct {
	pgtype.Numeric
}

// IsZero reports whether an accrual is absent.
func (a accrualResponse) IsZero() bool {
	return !a.Valid
}

// List returns the authenticated user's uploaded orders as JSON.
func (h *OrdersTransportHTTP) List(w http.ResponseWriter, r *http.Request) {
	userID, ok := httpserver.UserIDFromContext(r.Context())
	if !ok {
		http.Error(w, http.StatusText(http.StatusUnauthorized), http.StatusUnauthorized)
		return
	}

	orders, err := h.ordersService.List(r.Context(), userID)
	if err != nil {
		httpserver.InternalError(w, h.log, "list user orders", err)
		return
	}
	if len(orders) == 0 {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	response := toOrderResponses(orders)
	httpserver.WriteJSON(w, h.log, "user orders", response)
}

func toOrderResponses(orders []models.Order) []orderResponse {
	response := make([]orderResponse, 0, len(orders))
	for i := range orders {
		order := &orders[i]
		response = append(response, orderResponse{
			Number:     order.Number,
			Status:     order.Status,
			Accrual:    accrualResponse{Numeric: order.Accrual},
			UploadedAt: order.UploadedAt.UTC(),
		})
	}
	return response
}
