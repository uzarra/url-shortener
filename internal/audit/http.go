package audit

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

const httpClientTimeout = 5 * time.Second

var _ Observer = (*HTTPObserver)(nil)

// HTTPObserver sends audit events to a remote receiver over HTTP.
type HTTPObserver struct {
	url    string
	client *http.Client
}

// NewHTTPObserver returns an HTTPObserver that sends events to rawURL. It returns
// an error if rawURL is not an absolute http or https URL. The error does not
// contain rawURL, since it may hold credentials.
func NewHTTPObserver(rawURL string) (*HTTPObserver, error) {
	if err := validateURL(rawURL); err != nil {
		return nil, fmt.Errorf("invalid audit url: %w", err)
	}
	return &HTTPObserver{
		url: rawURL,
		client: &http.Client{
			Timeout:   httpClientTimeout,
			Transport: newRetryTransport(http.DefaultTransport),
		},
	}, nil
}

func withoutURL(err error) error {
	if urlErr, ok := errors.AsType[*url.Error](err); ok {
		return urlErr.Err
	}
	return err
}

func validateURL(rawURL string) error {
	u, err := url.ParseRequestURI(rawURL)
	if err != nil {
		return errors.New("malformed url")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return errors.New("scheme must be http or https")
	}
	if u.Hostname() == "" {
		return errors.New("host must not be empty")
	}
	return nil
}

// Notify sends e as JSON in a POST request. Network errors and the 5xx and 429
// statuses are retried a limited number of times while ctx allows, so the receiver
// may get the same event more than once. A final response status outside the 2xx
// range is an error. Errors do not contain the receiver URL.
func (o *HTTPObserver) Notify(ctx context.Context, e Event) error {
	data, err := json.Marshal(e)
	if err != nil {
		return fmt.Errorf("marshal audit event: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, o.url, bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("build audit request: %w", withoutURL(err))
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := o.client.Do(req)
	if err != nil {
		return fmt.Errorf("send audit event: %w", withoutURL(err))
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("audit receiver responded with status %d", resp.StatusCode)
	}
	return nil
}
