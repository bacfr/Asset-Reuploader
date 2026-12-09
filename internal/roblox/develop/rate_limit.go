package develop

import (
	"net/http"
	"strconv"
	"strings"
	"time"
)

type RateLimitError struct {
	RetryAfter time.Duration
}

func (e *RateLimitError) Error() string { return "asset lookup rate limited" }

func lookupRetryAfter(raw string, now time.Time) time.Duration {
	raw = strings.TrimSpace(raw)
	const maxSeconds = int64((1<<63 - 1) / time.Second)
	if seconds, err := strconv.ParseInt(raw, 10, 64); err == nil && seconds >= 0 {
		return time.Duration(min(seconds, maxSeconds)) * time.Second
	}
	if retryAt, err := http.ParseTime(raw); err == nil {
		return max(0, retryAt.Sub(now))
	}
	return 0
}
