package main

import (
	"encoding/json"
	"math/rand/v2"
	"net/http"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nikitavaulin/gophermart/internal/models"
)

func TestIntegrationLongOrderUploadPostgres(t *testing.T) {
	pool, uri := openTestDatabase(t)
	client, baseURL := startBalanceTestServer(t, uri, "")
	alice := registerBalanceTestUser(t, client, baseURL, "alice")
	bob := registerBalanceTestUser(t, client, baseURL, "bob")
	first := longTestOrderNumber(t, 1)
	second := longTestOrderNumber(t, 2)

	uploadTestOrder(t, client, baseURL, alice, first, http.StatusAccepted)
	uploadTestOrder(t, client, baseURL, alice, first, http.StatusOK)
	uploadTestOrder(t, client, baseURL, bob, first, http.StatusConflict)
	uploadTestOrder(t, client, baseURL, alice, second, http.StatusAccepted)

	_, err := pool.Exec(t.Context(), "UPDATE orders SET uploaded_at = '2020-12-09T12:00:00Z'")
	require.NoError(t, err)
	response := getUserAPI(t, client, baseURL+"/api/user/orders", alice)
	require.Equal(t, http.StatusOK, response.statusCode)
	var orders []struct {
		Number string `json:"number"`
	}
	require.NoError(t, json.Unmarshal(response.body, &orders))
	require.Len(t, orders, 2)
	want := []string{first, second}
	slices.Sort(want)
	require.Equal(t, want, []string{orders[0].Number, orders[1].Number})
}

func longTestOrderNumber(t *testing.T, seed uint64) string {
	t.Helper()
	// Use varied digits so PostgreSQL compression cannot hide the index limit.
	random := rand.New(rand.NewPCG(seed, 0))
	number := make([]byte, 10_000)
	number[0] = '0'
	for i := 1; i < len(number)-1; i++ {
		number[i] = '0' + byte(random.IntN(10))
	}
	for digit := byte('0'); digit <= '9'; digit++ {
		number[len(number)-1] = digit
		if candidate := string(number); models.ValidOrderNumber(candidate) {
			return candidate
		}
	}
	t.Fatal("could not generate a valid long order number")
	return ""
}
