// Package accrual provides the HTTP client for the loyalty calculation service.
package accrual

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"go.uber.org/zap"

	"github.com/nikitavaulin/gophermart/internal/models"
)

// Client retrieves order calculations from the accrual service.
type Client struct {
	address string
	client  *http.Client
	log     *zap.Logger
}

// OrderResult contains the calculation status and optional accrual for an order.
// Accrual is nil when the service omits the amount.
type OrderResult struct {
	Number  string             `json:"order"`
	Status  models.OrderStatus `json:"status"`
	Accrual *pgtype.Numeric    `json:"accrual,omitempty"`
}

// RateLimitError indicates that the accrual service returned HTTP 429.
// RetryAfter is nil when the service provides no valid delay.
type RateLimitError struct {
	RetryAfter *time.Duration
}

// Error returns a description of the rate limit response.
func (e *RateLimitError) Error() string {
	if e.RetryAfter == nil {
		return "accrual returned HTTP 429 without valid Retry-After"
	}
	return fmt.Sprintf("accrual returned HTTP 429, retry after %s", *e.RetryAfter)
}

// New creates an accrual client with the given base address, request timeout and logger.
func New(address string, timeout time.Duration, log *zap.Logger) *Client {
	return &Client{
		address: strings.TrimRight(address, "/"),
		client:  &http.Client{Timeout: timeout},
		log:     log,
	}
}

// GetOrder fetches an order calculation and returns nil when the order is unknown.
// A rate limit response is returned as *RateLimitError.
func (c *Client) GetOrder(ctx context.Context, number string) (result *OrderResult, err error) {
	started := time.Now()
	var statusCode int
	defer func() {
		c.logOrderResult(number, statusCode, result, err, time.Since(started))
	}()

	endpoint := c.address + "/api/orders/" + url.PathEscape(number)
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("create accrual request: %w", err)
	}

	c.logOrderRequest(number, request)
	response, err := c.client.Do(request)
	if response != nil {
		statusCode = response.StatusCode
	}
	if err != nil {
		return nil, fmt.Errorf("request accrual calculation: %w", err)
	}
	defer response.Body.Close()

	switch statusCode {
	case http.StatusOK:
		return readOrderResult(response.Body, number)
	case http.StatusNoContent:
		return nil, nil
	case http.StatusTooManyRequests:
		return nil, &RateLimitError{RetryAfter: parseRetryAfter(response.Header.Get("Retry-After"))}
	default:
		return nil, fmt.Errorf("accrual returned HTTP %d", statusCode)
	}
}

func readOrderResult(body io.Reader, number string) (*OrderResult, error) {
	result, err := decodeOrderResult(body)
	if err != nil {
		return nil, err
	}
	if result.Number == "" || result.Number != number {
		return nil, fmt.Errorf("unexpected accrual order number %q, expected %q", result.Number, number)
	}

	result.Status, err = normalizeOrderStatus(result.Status)
	if err != nil {
		return nil, err
	}
	if err := validateAccrual(result); err != nil {
		return nil, err
	}

	return result, nil
}

func decodeOrderResult(body io.Reader) (*OrderResult, error) {
	data, err := io.ReadAll(body)
	if err != nil {
		return nil, fmt.Errorf("read accrual response: %w", err)
	}

	var result OrderResult
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, fmt.Errorf("decode accrual response: %w", err)
	}
	return &result, nil
}

func normalizeOrderStatus(status models.OrderStatus) (models.OrderStatus, error) {
	switch status {
	case "REGISTERED":
		return models.OrderStatusNew, nil
	case models.OrderStatusProcessing, models.OrderStatusInvalid, models.OrderStatusProcessed:
		return status, nil
	default:
		return "", fmt.Errorf("unexpected accrual order status %q", status)
	}
}

func validateAccrual(result *OrderResult) error {
	if result.Accrual == nil {
		return nil
	}
	if result.Status != models.OrderStatusProcessed {
		return fmt.Errorf("unexpected accrual for order status %q", result.Status)
	}
	if result.Accrual.NaN || result.Accrual.InfinityModifier != pgtype.Finite ||
		(result.Accrual.Int != nil && result.Accrual.Int.Sign() < 0) {
		return fmt.Errorf("invalid accrual amount for order %q", result.Number)
	}

	return nil
}

func parseRetryAfter(header string) *time.Duration {
	seconds, err := strconv.ParseUint(header, 10, 64)
	if err != nil || seconds > math.MaxInt64/uint64(time.Second) {
		return nil
	}
	delay := time.Duration(seconds) * time.Second
	return &delay
}
