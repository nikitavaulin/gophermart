package postgres

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestPoolOperationTimeDefault(t *testing.T) {
	var pool Pool
	assert.Equal(t, 10*time.Minute, pool.OperationTime())
}

func TestPoolOperationTimeCustom(t *testing.T) {
	pool := Pool{opTime: 250 * time.Millisecond}
	assert.Equal(t, 250*time.Millisecond, pool.OperationTime())
}
