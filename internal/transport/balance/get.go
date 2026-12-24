package balance_transport_http

import (
	"net/http"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/nikitavaulin/gophermart/internal/httpserver"
)

type balanceResponse struct {
	Current   pgtype.Numeric `json:"current"`
	Withdrawn pgtype.Numeric `json:"withdrawn"`
}

func (h *Transport) Get(w http.ResponseWriter, r *http.Request) {
	userID, ok := httpserver.UserIDFromContext(r.Context())
	if !ok {
		http.Error(w, http.StatusText(http.StatusUnauthorized), http.StatusUnauthorized)
		return
	}

	result, err := h.service.Get(r.Context(), userID)
	if err != nil {
		httpserver.InternalError(w, h.log, "get user balance", err)
		return
	}

	httpserver.WriteJSON(w, h.log, "user balance", balanceResponse{
		Current:   result.Current,
		Withdrawn: result.Withdrawn,
	})
}
