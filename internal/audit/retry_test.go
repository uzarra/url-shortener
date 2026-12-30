package audit

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func testRetryTransport() *retryTransport {
	return &retryTransport{
		next:           http.DefaultTransport,
		maxAttempts:    3,
		baseDelay:      time.Millisecond,
		attemptTimeout: time.Second,
	}
}

func postWithRetry(t *testing.T, ctx context.Context, rt *retryTransport, url string) (int, error) {
	t.Helper()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, strings.NewReader("payload"))
	require.NoError(t, err)
	resp, err := (&http.Client{Transport: rt}).Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	return resp.StatusCode, nil
}

func TestRetryTransport_Statuses(t *testing.T) {
	tests := []struct {
		name         string
		statuses     []int
		wantStatus   int
		wantAttempts int32
	}{
		{"success", []int{200}, 200, 1},
		{"recovers after 503", []int{503, 200}, 200, 2},
		{"recovers after 429", []int{429, 429, 200}, 200, 3},
		{"gives up", []int{500, 502, 503}, 503, 3},
		{"does not retry 400", []int{400}, 400, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var attempts atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				n := int(attempts.Add(1))
				body, err := io.ReadAll(r.Body)
				assert.NoError(t, err)
				assert.Equal(t, "payload", string(body))
				w.WriteHeader(tt.statuses[min(n, len(tt.statuses))-1])
			}))
			defer srv.Close()

			status, err := postWithRetry(t, context.Background(), testRetryTransport(), srv.URL)
			require.NoError(t, err)
			assert.Equal(t, tt.wantStatus, status)
			assert.Equal(t, tt.wantAttempts, attempts.Load())
		})
	}
}

func TestRetryTransport_RetriesBrokenConnection(t *testing.T) {
	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if attempts.Add(1) == 1 {
			panic(http.ErrAbortHandler)
		}
	}))
	defer srv.Close()

	status, err := postWithRetry(t, context.Background(), testRetryTransport(), srv.URL)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, status)
	assert.Equal(t, int32(2), attempts.Load())
}

func TestRetryTransport_RetriesSlowAttempt(t *testing.T) {
	var attempts atomic.Int32
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if attempts.Add(1) == 1 {
			<-release
		}
	}))
	defer srv.Close()
	defer close(release)

	rt := testRetryTransport()
	rt.attemptTimeout = 200 * time.Millisecond
	status, err := postWithRetry(t, context.Background(), rt, srv.URL)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, status)
	assert.Equal(t, int32(2), attempts.Load())
}

func TestRetryTransport_StopsWhenContextIsDone(t *testing.T) {
	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts.Add(1)
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	rt := testRetryTransport()
	rt.baseDelay = time.Minute
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	_, err := postWithRetry(t, ctx, rt, srv.URL)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Equal(t, int32(1), attempts.Load())
}
