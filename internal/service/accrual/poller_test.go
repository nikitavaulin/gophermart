package accrual

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"testing/synctest"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/nikitavaulin/gophermart/internal/accrual"
	"github.com/nikitavaulin/gophermart/internal/models"
)

const testPollInterval = 5 * time.Second

func TestRunRetriesPendingOrderUntilProcessed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		start := time.Now()
		const number = "00012345678903"
		var amount pgtype.Numeric
		require.NoError(t, amount.Scan("12345678901234567890.123456789"))

		responses := []*accrual.OrderResult{
			nil,
			{Number: number, Status: models.OrderStatusNew},
			{Number: number, Status: models.OrderStatusProcessing},
			{Number: number, Status: models.OrderStatusProcessed, Accrual: &amount},
		}
		var applied []accrual.OrderResult
		var requestTimes []time.Duration
		listCalls := 0
		repo := repositoryStub{
			listPending: func(gotCtx context.Context) ([]string, error) {
				assert.Equal(t, ctx, gotCtx)
				listCalls++
				require.LessOrEqual(t, listCalls, 5)
				if len(applied) > 0 && applied[len(applied)-1].Status == models.OrderStatusProcessed {
					cancel()
					return nil, nil
				}
				return []string{number}, nil
			},
			applyCalculation: func(gotCtx context.Context, number string, status models.OrderStatus, amount *pgtype.Numeric) error {
				assert.Equal(t, ctx, gotCtx)
				applied = append(applied, accrual.OrderResult{Number: number, Status: status, Accrual: amount})
				return nil
			},
		}
		client := getOrderFunc(func(gotCtx context.Context, gotNumber string) (*accrual.OrderResult, error) {
			assert.Equal(t, ctx, gotCtx)
			assert.Equal(t, number, gotNumber)
			require.Less(t, len(requestTimes), len(responses))
			response := responses[len(requestTimes)]
			requestTimes = append(requestTimes, time.Since(start))
			return response, nil
		})

		New(repo, client, testPollInterval, zap.NewNop()).Run(ctx)

		assert.Equal(t, []time.Duration{0, testPollInterval, 2 * testPollInterval, 3 * testPollInterval}, requestTimes)
		assert.Equal(t, []accrual.OrderResult{*responses[2], *responses[3]}, applied)
		assert.Equal(t, 5, listCalls)
	})
}

func TestRunAppliesFinalResultsSequentially(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		var zero pgtype.Numeric
		require.NoError(t, zero.Scan("0"))
		numbers := []string{"18", "59", "0"}
		responses := []accrual.OrderResult{
			{Number: "18", Status: models.OrderStatusInvalid},
			{Number: "59", Status: models.OrderStatusProcessed},
			{Number: "0", Status: models.OrderStatusProcessed, Accrual: &zero},
		}
		var events []string
		var applied []accrual.OrderResult
		listCalls := 0
		repo := repositoryStub{
			listPending: func(context.Context) ([]string, error) {
				listCalls++
				require.LessOrEqual(t, listCalls, 2)
				if listCalls == 1 {
					return numbers, nil
				}
				cancel()
				return nil, nil
			},
			applyCalculation: func(_ context.Context, number string, status models.OrderStatus, amount *pgtype.Numeric) error {
				events = append(events, "apply "+number)
				applied = append(applied, accrual.OrderResult{Number: number, Status: status, Accrual: amount})
				return nil
			},
		}
		requests := 0
		client := getOrderFunc(func(_ context.Context, number string) (*accrual.OrderResult, error) {
			events = append(events, "get "+number)
			require.Less(t, requests, len(responses))
			response := &responses[requests]
			requests++
			assert.Equal(t, response.Number, number)
			return response, nil
		})

		New(repo, client, testPollInterval, zap.NewNop()).Run(ctx)

		assert.Equal(t, []string{"get 18", "apply 18", "get 59", "apply 59", "get 0", "apply 0"}, events)
		assert.Equal(t, responses, applied)
	})
}

func TestRunPausesAllRequestsAfterRateLimit(t *testing.T) {
	minute := time.Minute
	zero := time.Duration(0)
	for _, tt := range []struct {
		name       string
		retryAfter *time.Duration
		wantDelay  time.Duration
	}{
		{"retry after", &minute, time.Minute},
		{"missing or invalid retry after", nil, testPollInterval},
		{"zero retry after", &zero, testPollInterval},
	} {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				start := time.Now()
				type request struct {
					number string
					at     time.Duration
				}
				var requests []request
				var listTimes []time.Duration
				repo := repositoryStub{
					listPending: func(context.Context) ([]string, error) {
						listTimes = append(listTimes, time.Since(start))
						require.LessOrEqual(t, len(listTimes), 2)
						if len(listTimes) == 1 {
							return []string{"18", "59"}, nil
						}
						cancel()
						return nil, nil
					},
				}
				client := getOrderFunc(func(_ context.Context, number string) (*accrual.OrderResult, error) {
					requests = append(requests, request{number, time.Since(start)})
					require.LessOrEqual(t, len(requests), 3)
					if len(requests) == 1 {
						return nil, fmt.Errorf("request accrual: %w", &accrual.RateLimitError{RetryAfter: tt.retryAfter})
					}
					return nil, nil
				})

				New(repo, client, testPollInterval, zap.NewNop()).Run(ctx)

				assert.Equal(t, []request{{"18", 0}, {"59", tt.wantDelay}}, requests)
				assert.Equal(t, []time.Duration{0, tt.wantDelay + testPollInterval}, listTimes)
			})
		})
	}
}

func TestRunContinuesPollingLaterOrdersAfterRepeatedRateLimits(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		start := time.Now()
		retryAfter := time.Minute
		type request struct {
			number string
			at     time.Duration
		}
		wantRequests := []request{
			{"18", 0},
			{"59", retryAfter},
			{"18", retryAfter + testPollInterval},
			{"0", 2*retryAfter + testPollInterval},
		}
		var requests []request
		var applied []string
		listCalls := 0
		repo := repositoryStub{
			listPending: func(context.Context) ([]string, error) {
				listCalls++
				switch listCalls {
				case 1:
					return []string{"18", "59"}, nil
				case 2:
					return []string{"18", "0"}, nil
				default:
					cancel()
					return nil, nil
				}
			},
			applyCalculation: func(_ context.Context, number string, _ models.OrderStatus, _ *pgtype.Numeric) error {
				applied = append(applied, number)
				return nil
			},
		}
		client := getOrderFunc(func(_ context.Context, number string) (*accrual.OrderResult, error) {
			attempt := request{number, time.Since(start)}
			require.Less(t, len(requests), len(wantRequests), "unexpected request: %+v", attempt)
			require.Equal(t, wantRequests[len(requests)], attempt)
			requests = append(requests, attempt)
			if number == "18" {
				return nil, &accrual.RateLimitError{RetryAfter: &retryAfter}
			}
			return &accrual.OrderResult{Number: number, Status: models.OrderStatusProcessed}, nil
		})

		New(repo, client, testPollInterval, zap.NewNop()).Run(ctx)

		assert.Len(t, requests, len(wantRequests))
		assert.Equal(t, []string{"59", "0"}, applied)
		assert.Equal(t, 3, listCalls)
	})
}

func TestRunRetriesAfterClientAndRepositoryErrors(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		start := time.Now()
		databaseErr := errors.New("database unavailable")
		clientErr := errors.New("accrual unavailable")
		var listTimes []time.Duration
		var requested, applied []string
		requestAttempts := make(map[string]int)
		applyAttempts := make(map[string]int)
		repo := repositoryStub{
			listPending: func(context.Context) ([]string, error) {
				listTimes = append(listTimes, time.Since(start))
				require.LessOrEqual(t, len(listTimes), 4)
				switch len(listTimes) {
				case 1:
					return nil, databaseErr
				case 2:
					return []string{"18", "59", "0"}, nil
				case 3:
					return []string{"18", "59"}, nil
				default:
					cancel()
					return nil, nil
				}
			},
			applyCalculation: func(_ context.Context, number string, status models.OrderStatus, amount *pgtype.Numeric) error {
				applied = append(applied, number)
				applyAttempts[number]++
				if number == "59" && applyAttempts[number] == 1 {
					return databaseErr
				}
				return nil
			},
		}
		client := getOrderFunc(func(_ context.Context, number string) (*accrual.OrderResult, error) {
			requested = append(requested, number)
			requestAttempts[number]++
			if number == "18" && requestAttempts[number] == 1 {
				return nil, clientErr
			}
			return &accrual.OrderResult{Number: number, Status: models.OrderStatusProcessed}, nil
		})

		New(repo, client, testPollInterval, zap.NewNop()).Run(ctx)

		assert.Equal(t, []time.Duration{0, testPollInterval, 2 * testPollInterval, 3 * testPollInterval}, listTimes)
		assert.Equal(t, []string{"18", "59", "0", "18", "59"}, requested)
		assert.Equal(t, []string{"59", "0", "18", "59"}, applied)
	})
}

func TestRunStopsWaitingOnCancellation(t *testing.T) {
	minute := time.Minute
	for _, tt := range []struct {
		name    string
		pending []string
	}{
		{"waiting for next poll", nil},
		{"waiting after rate limit", []string{"18", "59"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				start := time.Now()
				listCalls := 0
				requestCalls := 0
				repo := repositoryStub{
					listPending: func(context.Context) ([]string, error) {
						listCalls++
						require.LessOrEqual(t, listCalls, 1)
						return tt.pending, nil
					},
				}
				client := getOrderFunc(func(_ context.Context, number string) (*accrual.OrderResult, error) {
					requestCalls++
					require.LessOrEqual(t, requestCalls, 1)
					assert.Equal(t, "18", number)
					return nil, &accrual.RateLimitError{RetryAfter: &minute}
				})
				go func() {
					time.Sleep(time.Second)
					cancel()
				}()

				New(repo, client, testPollInterval, zap.NewNop()).Run(ctx)

				assert.Equal(t, time.Second, time.Since(start))
				assert.Equal(t, 1, listCalls)
				if len(tt.pending) == 0 {
					assert.Zero(t, requestCalls)
				} else {
					assert.Equal(t, 1, requestCalls)
				}
			})
		})
	}
}

func TestRunStopsPollingWhenRequestIsCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	listCalls := 0
	requestCalls := 0
	repo := repositoryStub{
		listPending: func(context.Context) ([]string, error) {
			listCalls++
			require.Equal(t, 1, listCalls)
			return []string{"18", "59"}, nil
		},
	}
	client := getOrderFunc(func(gotCtx context.Context, number string) (*accrual.OrderResult, error) {
		requestCalls++
		require.Equal(t, 1, requestCalls)
		assert.Equal(t, ctx, gotCtx)
		assert.Equal(t, "18", number)
		cancel()
		return nil, gotCtx.Err()
	})

	New(repo, client, testPollInterval, zap.NewNop()).Run(ctx)

	assert.Equal(t, 1, listCalls)
	assert.Equal(t, 1, requestCalls)
}

func TestRunSkipsPollingWhenContextIsCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	New(repositoryStub{}, getOrderFunc(nil), testPollInterval, zap.NewNop()).Run(ctx)
}

type repositoryStub struct {
	listPending      func(context.Context) ([]string, error)
	applyCalculation func(context.Context, string, models.OrderStatus, *pgtype.Numeric) error
}

func (s repositoryStub) ListPending(ctx context.Context) ([]string, error) {
	return s.listPending(ctx)
}

func (s repositoryStub) ApplyCalculation(ctx context.Context, number string, status models.OrderStatus, amount *pgtype.Numeric) error {
	return s.applyCalculation(ctx, number, status, amount)
}

type getOrderFunc func(context.Context, string) (*accrual.OrderResult, error)

func (f getOrderFunc) GetOrder(ctx context.Context, number string) (*accrual.OrderResult, error) {
	return f(ctx, number)
}
