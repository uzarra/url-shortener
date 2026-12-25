package audit

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

const httpClientTimeout = 5 * time.Second

var _ Observer = (*HTTPObserver)(nil)

// HTTPObserver sends audit events to a remote receiver over HTTP.
type HTTPObserver struct {
	url    string
	client *http.Client
}

// NewHTTPObserver returns an HTTPObserver that sends events to url.
func NewHTTPObserver(url string) *HTTPObserver {
	return &HTTPObserver{
		url:    url,
		client: &http.Client{Timeout: httpClientTimeout},
	}
}

// Notify sends e as JSON in a POST request. A response status outside the 2xx
// range is an error.
func (o *HTTPObserver) Notify(ctx context.Context, e Event) error {
	data, err := json.Marshal(e)
	if err != nil {
		return fmt.Errorf("marshal audit event: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, o.url, bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("build audit request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := o.client.Do(req)
	if err != nil {
		return fmt.Errorf("send audit event: %w", err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("audit receiver responded with status %d", resp.StatusCode)
	}
	return nil
}
