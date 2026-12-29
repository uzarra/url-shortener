package audit

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"time"
)

const (
	retryMaxAttempts    = 3
	retryBaseDelay      = 100 * time.Millisecond
	retryAttemptTimeout = 1500 * time.Millisecond
	retryMaxDrainBytes  = 64 << 10
)

var _ http.RoundTripper = (*retryTransport)(nil)

// retryTransport repeats requests that failed with a network error, a 5xx status
// or 429. The delay doubles after every attempt. A request with a body is repeated
// only if its GetBody is set.
type retryTransport struct {
	next           http.RoundTripper
	maxAttempts    int
	baseDelay      time.Duration
	attemptTimeout time.Duration
}

func newRetryTransport(next http.RoundTripper) *retryTransport {
	return &retryTransport{
		next:           next,
		maxAttempts:    retryMaxAttempts,
		baseDelay:      retryBaseDelay,
		attemptTimeout: retryAttemptTimeout,
	}
}

// RoundTrip returns the first response that needs no retry or the result of the
// last attempt. It stops early when the request context is done.
func (t *retryTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Body != nil {
		defer req.Body.Close()
	}
	ctx := req.Context()
	replayable := req.Body == nil || req.Body == http.NoBody || req.GetBody != nil
	delay := t.baseDelay
	for attempt := 1; ; attempt++ {
		resp, err := t.try(req)
		if !shouldRetry(resp, err) || !replayable || attempt >= t.maxAttempts || ctx.Err() != nil {
			return resp, err
		}
		if resp != nil {
			_, _ = io.CopyN(io.Discard, resp.Body, retryMaxDrainBytes)
			resp.Body.Close()
		}
		if err := wait(ctx, delay); err != nil {
			return nil, err
		}
		delay *= 2
	}
}

func (t *retryTransport) try(req *http.Request) (*http.Response, error) {
	ctx, cancel := context.WithTimeout(req.Context(), t.attemptTimeout)
	attempt := req.Clone(ctx)
	if req.GetBody != nil {
		body, err := req.GetBody()
		if err != nil {
			cancel()
			return nil, fmt.Errorf("rewind request body: %w", err)
		}
		attempt.Body = body
	}
	resp, err := t.next.RoundTrip(attempt)
	if err != nil {
		cancel()
		return nil, err
	}
	resp.Body = &cancelBody{ReadCloser: resp.Body, cancel: cancel}
	return resp, nil
}

func shouldRetry(resp *http.Response, err error) bool {
	if err != nil {
		return true
	}
	return resp.StatusCode >= http.StatusInternalServerError || resp.StatusCode == http.StatusTooManyRequests
}

func wait(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

type cancelBody struct {
	io.ReadCloser
	cancel context.CancelFunc
}

// Close closes the body and releases the context of the attempt.
func (b *cancelBody) Close() error {
	defer b.cancel()
	return b.ReadCloser.Close()
}
