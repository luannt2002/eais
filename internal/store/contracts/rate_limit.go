package contracts

import (
	"context"
	"time"
)

type RateLimitStore interface {
	IncrementWindow(ctx context.Context, key string, window time.Duration, limit int) (bool, time.Duration, error)
}
