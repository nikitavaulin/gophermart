// Package models defines the domain models used by Gophermart.
package models

import (
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

// OrderStatus describes the state of an uploaded order.
type OrderStatus string

const (
	// OrderStatusNew indicates an order awaiting processing.
	OrderStatusNew OrderStatus = "NEW"
	// OrderStatusProcessing indicates that the accrual is being calculated.
	OrderStatusProcessing OrderStatus = "PROCESSING"
	// OrderStatusInvalid indicates an order rejected by the accrual system.
	OrderStatusInvalid OrderStatus = "INVALID"
	// OrderStatusProcessed indicates a completed accrual calculation.
	OrderStatusProcessed OrderStatus = "PROCESSED"
)

// Order represents an order uploaded by a user.
type Order struct {
	Number     string
	Status     OrderStatus
	Accrual    pgtype.Numeric
	UploadedAt time.Time
}
