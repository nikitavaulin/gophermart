// Package orders_service implements operations on uploaded orders.
package orders_service

import (
	"context"

	"github.com/nikitavaulin/gophermart/internal/models"
)

// OrdersRepository stores uploaded orders.
type OrdersRepository interface {
	Upload(ctx context.Context, userID int64, number string) (created bool, err error)
	List(ctx context.Context, userID int64) ([]models.Order, error)
}

// OrdersService validates and manages uploaded orders.
type OrdersService struct {
	repo OrdersRepository
}

// New creates an order service with its repository.
func New(repo OrdersRepository) *OrdersService {
	return &OrdersService{repo: repo}
}
