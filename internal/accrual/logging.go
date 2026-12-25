package accrual

import (
	"net/http"
	"time"

	"go.uber.org/zap"
)

func (c *Client) logOrderRequest(number string, request *http.Request) {
	c.log.Info("sending accrual request",
		zap.String("order", number),
		zap.String("method", request.Method),
		zap.String("path", request.URL.EscapedPath()),
	)
}

func (c *Client) logOrderResult(number string, statusCode int, result *OrderResult, err error, duration time.Duration) {
	fields := []zap.Field{
		zap.String("order", number),
		zap.Duration("duration", duration),
		zap.Error(err),
	}
	if statusCode != 0 {
		fields = append(fields, zap.Int("http_status", statusCode))
	}
	if result != nil {
		fields = append(fields, zap.String("order_status", string(result.Status)))
		if result.Accrual != nil {
			fields = append(fields, zap.Reflect("accrual", result.Accrual))
		}
	}
	c.log.Info("accrual request completed", fields...)
}
