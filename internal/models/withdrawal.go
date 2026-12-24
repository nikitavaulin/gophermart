package models

import (
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

// Withdrawal records loyalty points spent on an order.
type Withdrawal struct {
	OrderNumber string
	Sum         pgtype.Numeric
	ProcessedAt time.Time
}
