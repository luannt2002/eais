package governance

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/luannt2002/eais/pkg/safenet"
)

var _ safenet.WindowCounterStore = (*GovRepo)(nil)

func (s *GovRepo) IncrementWindow(ctx context.Context, key string, window time.Duration, limit int) (bool, time.Duration, error) {
	if s == nil || !s.db.Ready() {
		return true, 0, nil
	}
	k := strings.TrimSpace(key)
	if k == "" || limit <= 0 {
		return true, 0, nil
	}
	if window <= 0 {
		window = time.Minute
	}
	now := time.Now().UTC()
	exp := now.Add(window)
	var count int64
	var currentExp time.Time
	err := s.db.Pool().QueryRow(ctx, `
		INSERT INTO eais_rate_limits (bucket_key, window_start, hit_count, expires_at)
		VALUES ($1, $2, 1, $3)
		ON CONFLICT (bucket_key) DO UPDATE
		SET window_start = CASE WHEN eais_rate_limits.expires_at <= $2 THEN $2 ELSE eais_rate_limits.window_start END,
		    hit_count    = CASE WHEN eais_rate_limits.expires_at <= $2 THEN 1  ELSE eais_rate_limits.hit_count + 1 END,
		    expires_at   = CASE WHEN eais_rate_limits.expires_at <= $2 THEN $3 ELSE eais_rate_limits.expires_at END
		RETURNING hit_count, expires_at`,
		k, now, exp).Scan(&count, &currentExp)
	if err != nil {
		return false, 0, fmt.Errorf("pgstore: rate limit increment failed: %w", err)
	}
	if count > int64(limit) {
		retry := time.Until(currentExp)
		if retry < time.Second {
			retry = time.Second
		}
		return false, retry, nil
	}
	return true, 0, nil
}
