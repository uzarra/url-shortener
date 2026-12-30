// Package model defines the domain types shared by the service and
// repository layers.
package model

// URL is a stored shortened URL.
type URL struct {
	// ShortID is the identifier in the short URL path, without the base URL.
	ShortID string
	// OriginalURL is the URL that was shortened.
	OriginalURL string
	// UserID is the owner of the URL; it is empty if the owner is unknown.
	UserID string
	// DeletedFlag reports whether the owner has deleted the URL.
	DeletedFlag bool
}

// BatchItem is a URL to shorten as part of a batch. CorrelationID is chosen by
// the client to match results to items.
type BatchItem struct {
	CorrelationID string
	OriginalURL   string
}

// BatchResult is the result of shortening the BatchItem with the same
// CorrelationID. ShortURL is a full URL.
type BatchResult struct {
	CorrelationID string
	ShortURL      string
}

// UserURL is a URL shortened by a user. ShortURL is a full URL.
type UserURL struct {
	ShortURL    string
	OriginalURL string
}

// DeleteRequest asks to delete the URL ShortID on behalf of the user UserID.
type DeleteRequest struct {
	UserID  string
	ShortID string
}
