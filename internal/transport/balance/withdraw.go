package balance_transport_http

import (
	"errors"
	"math"
	"net/http"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/nikitavaulin/gophermart/internal/apperrors"
	"github.com/nikitavaulin/gophermart/internal/httpserver"
)

type withdrawalRequest struct {
	Order string         `json:"order"`
	Sum   pgtype.Numeric `json:"sum"`
}

func (h *Transport) withdraw(w http.ResponseWriter, r *http.Request) {
	userID, ok := httpserver.UserIDFromContext(r.Context())
	if !ok {
		http.Error(w, http.StatusText(http.StatusUnauthorized), http.StatusUnauthorized)
		return
	}

	if !httpserver.IsJSONContentType(r.Header.Get("Content-Type")) {
		http.Error(w, "expected application/json", http.StatusBadRequest)
		return
	}
	var request *withdrawalRequest
	if err := httpserver.ParseRequestBodyJSON(w, r, math.MaxInt64, &request); err != nil || request == nil {
		http.Error(w, "invalid JSON body", http.StatusBadRequest)
		return
	}

	err := h.service.Withdraw(r.Context(), userID, request.Order, request.Sum)
	switch {
	case err == nil:
		w.WriteHeader(http.StatusOK)

	case errors.Is(err, apperrors.ErrInvalidOrderNumber):
		http.Error(w, http.StatusText(http.StatusUnprocessableEntity), http.StatusUnprocessableEntity)

	case errors.Is(err, apperrors.ErrInvalidWithdrawalAmount):
		http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)

	case errors.Is(err, apperrors.ErrInsufficientFunds):
		http.Error(w, http.StatusText(http.StatusPaymentRequired), http.StatusPaymentRequired)

	case errors.Is(err, apperrors.ErrWithdrawalConflict):
		http.Error(w, http.StatusText(http.StatusConflict), http.StatusConflict)

	default:
		httpserver.InternalError(w, h.log, "withdraw loyalty points", err)
	}
}
