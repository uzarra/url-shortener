// Package api defines the JSON request and response bodies of the HTTP API.
package api

// ShortenRequest is the request body of POST /api/shorten.
type ShortenRequest struct {
	// URL is the original URL to shorten.
	URL string `json:"url"`
}

// ShortenResponse is the response body of POST /api/shorten.
type ShortenResponse struct {
	// Result is the full short URL.
	Result string `json:"result"`
}

// ShortenBatchRequestItem is an element of the request array of
// POST /api/shorten/batch.
type ShortenBatchRequestItem struct {
	CorrelationID string `json:"correlation_id"`
	OriginalURL   string `json:"original_url"`
}

// ShortenBatchResponseItem is an element of the response array of
// POST /api/shorten/batch. CorrelationID matches the one in the request.
type ShortenBatchResponseItem struct {
	CorrelationID string `json:"correlation_id"`
	ShortURL      string `json:"short_url"`
}

// UserURLResponseItem is an element of the response array of
// GET /api/user/urls.
type UserURLResponseItem struct {
	ShortURL    string `json:"short_url"`
	OriginalURL string `json:"original_url"`
}
