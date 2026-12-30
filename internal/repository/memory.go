// Package repository provides in-memory, file and PostgreSQL URL storages.
package repository

import (
	"context"
	"errors"
	"sync"

	"github.com/uzarra/url-shortener/internal/model"
)

// Errors returned by all storages.
var (
	// ErrNotFound means that there is no such URL.
	ErrNotFound = errors.New("url not found")
	// ErrAlreadyExists means that the short ID is already taken.
	ErrAlreadyExists = errors.New("id already exists")
	// ErrConflict means that the original URL is already stored.
	ErrConflict = errors.New("url conflict")
	// ErrDeleted means that the URL has been deleted by its owner.
	ErrDeleted = errors.New("url deleted")
)

// Storage keeps URLs in memory. It is safe for concurrent use.
type Storage struct {
	mu         sync.RWMutex
	urls       map[string]string
	byOriginal map[string]string
	byUser     map[string][]string
	owners     map[string]string
	deleted    map[string]struct{}
}

// NewStorage returns an empty Storage.
func NewStorage() *Storage {
	return &Storage{
		urls:       make(map[string]string),
		byOriginal: make(map[string]string),
		byUser:     make(map[string][]string),
		owners:     make(map[string]string),
		deleted:    make(map[string]struct{}),
	}
}

// Save stores url. It returns ErrAlreadyExists if the short ID is taken and
// ErrConflict if the original URL is already stored.
func (s *Storage) Save(_ context.Context, url model.URL) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.urls[url.ShortID]; ok {
		return ErrAlreadyExists
	}
	if _, ok := s.byOriginal[url.OriginalURL]; ok {
		return ErrConflict
	}
	s.urls[url.ShortID] = url.OriginalURL
	s.byOriginal[url.OriginalURL] = url.ShortID
	if url.UserID != "" {
		s.byUser[url.UserID] = append(s.byUser[url.UserID], url.ShortID)
		s.owners[url.ShortID] = url.UserID
	}
	if url.DeletedFlag {
		s.deleted[url.ShortID] = struct{}{}
	}
	return nil
}

// Load returns the original URL for the short ID. It returns ErrNotFound if
// there is no such ID and ErrDeleted if the URL has been deleted.
func (s *Storage) Load(_ context.Context, id string) (originalURL string, err error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	originalURL, ok := s.urls[id]
	if !ok {
		return "", ErrNotFound
	}
	if _, isDeleted := s.deleted[id]; isDeleted {
		return "", ErrDeleted
	}
	return originalURL, nil
}

// SaveBatch stores either all urls or none of them. The errors are the same as
// in Save and also apply to duplicates within the batch.
func (s *Storage) SaveBatch(_ context.Context, urls []model.URL) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	seen := make(map[string]struct{}, len(urls))
	seenOriginal := make(map[string]struct{}, len(urls))
	for _, u := range urls {
		if _, ok := s.urls[u.ShortID]; ok {
			return ErrAlreadyExists
		}
		if _, ok := seen[u.ShortID]; ok {
			return ErrAlreadyExists
		}
		if _, ok := s.byOriginal[u.OriginalURL]; ok {
			return ErrConflict
		}
		if _, ok := seenOriginal[u.OriginalURL]; ok {
			return ErrConflict
		}
		seen[u.ShortID] = struct{}{}
		seenOriginal[u.OriginalURL] = struct{}{}
	}
	for _, u := range urls {
		s.urls[u.ShortID] = u.OriginalURL
		s.byOriginal[u.OriginalURL] = u.ShortID
		if u.UserID != "" {
			s.byUser[u.UserID] = append(s.byUser[u.UserID], u.ShortID)
			s.owners[u.ShortID] = u.UserID
		}
		if u.DeletedFlag {
			s.deleted[u.ShortID] = struct{}{}
		}
	}
	return nil
}

// GetShortURLByOriginalURL returns the short ID for originalURL, even if the URL
// has been deleted, or ErrNotFound if it is not stored.
func (s *Storage) GetShortURLByOriginalURL(_ context.Context, originalURL string) (string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	shortID, ok := s.byOriginal[originalURL]
	if !ok {
		return "", ErrNotFound
	}
	return shortID, nil
}

// GetURLsByUserID returns the user's URLs that are not deleted, in the order they
// were saved.
func (s *Storage) GetURLsByUserID(_ context.Context, userID string) ([]model.URL, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	ids := s.byUser[userID]
	result := make([]model.URL, 0, len(ids))
	for _, id := range ids {
		if _, isDeleted := s.deleted[id]; isDeleted {
			continue
		}
		result = append(result, model.URL{ShortID: id, OriginalURL: s.urls[id], UserID: userID})
	}
	return result, nil
}

// DeleteURLs marks the requested URLs as deleted. Unknown URLs and URLs of other
// users are ignored.
func (s *Storage) DeleteURLs(_ context.Context, reqs []model.DeleteRequest) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, req := range reqs {
		if owner, ok := s.owners[req.ShortID]; ok && owner == req.UserID {
			s.deleted[req.ShortID] = struct{}{}
		}
	}
	return nil
}
