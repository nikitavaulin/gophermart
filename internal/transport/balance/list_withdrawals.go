package balance_transport_http

import (
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/nikitavaulin/gophermart/internal/httpserver"
	"github.com/nikitavaulin/gophermart/internal/models"
)

type withdrawalResponse struct {
	Order       string         `json:"order"`
	Sum         pgtype.Numeric `json:"sum"`
	ProcessedAt time.Time      `json:"processed_at"`
}

func (h *Transport) listWithdrawals(w http.ResponseWriter, r *http.Request) {
	userID, ok := httpserver.UserIDFromContext(r.Context())
	if !ok {
		http.Error(w, http.StatusText(http.StatusUnauthorized), http.StatusUnauthorized)
		return
	}

	withdrawals, err := h.service.ListWithdrawals(r.Context(), userID)
	if err != nil {
		httpserver.InternalError(w, h.log, "list user withdrawals", err)
		return
	}
	if len(withdrawals) == 0 {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	response := toWithdrawalResponses(withdrawals)
	httpserver.WriteJSON(w, h.log, "user withdrawals", response)
}

func toWithdrawalResponses(withdrawals []models.Withdrawal) []withdrawalResponse {
	response := make([]withdrawalResponse, 0, len(withdrawals))
	for _, withdrawal := range withdrawals {
		response = append(response, withdrawalResponse{
			Order:       withdrawal.OrderNumber,
			Sum:         withdrawal.Sum,
			ProcessedAt: withdrawal.ProcessedAt.UTC(),
		})
	}
	return response
}
