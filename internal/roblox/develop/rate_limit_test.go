package develop

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestMetadataThrottleCarriesRetryAfter(t *testing.T) {
	for _, tc := range []struct {
		header string
		want   time.Duration
	}{
		{"8", 8 * time.Second},
		{"", 0},
		{"not-a-delay", 0},
	} {
		resp := httptest.NewRecorder()
		resp.Header().Set("Retry-After", tc.header)
		resp.WriteHeader(http.StatusTooManyRequests)
		resp.Body.WriteString("slow down")
		_, err := decodeAssetsInfo(resp.Result())
		var limited *RateLimitError
		if !errors.As(err, &limited) || limited.RetryAfter != tc.want {
			t.Fatalf("Retry-After %q: got %#v, want %v", tc.header, err, tc.want)
		}
	}

	now := time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)
	if got := lookupRetryAfter(now.Add(time.Minute).Format(http.TimeFormat), now); got != time.Minute {
		t.Fatalf("absolute Retry-After = %v", got)
	}
}

func TestMalformedMetadataDoesNotCountAsSuccess(t *testing.T) {
	resp := &http.Response{StatusCode: http.StatusOK, Body: http.NoBody}
	if _, err := decodeAssetsInfo(resp); err == nil {
		t.Fatal("empty metadata response was counted as a successful lookup")
	}
}
