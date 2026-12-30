// Package service implements the business logic of the URL shortener.
package service

import (
	"context"
	"crypto/rand"
	"errors"
	"strings"

	"github.com/uzarra/url-shortener/internal/model"
	"github.com/uzarra/url-shortener/internal/repository"
)

const (
	idLength             = 8
	maxIDGenerateRetries = 5
	alphabet             = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
)

// ErrIncorrectInput means that a required argument is empty.
var ErrIncorrectInput = errors.New("input is incorrect")

// ErrIDGeneration means that no unused short ID was found in the allowed number
// of attempts.
var ErrIDGeneration = errors.New("id generation failed")

// ErrConflict means that the URL has already been shortened.
var ErrConflict = errors.New("url already shortened")

// ErrDeleted means that the URL has been deleted by its owner.
var ErrDeleted = errors.New("url deleted")

// Repository stores shortened URLs. Implementations report expected failures with
// the errors of the repository package.
type Repository interface {
	// Save stores a new URL.
	Save(ctx context.Context, url model.URL) error
	// Load returns the original URL for a short ID.
	Load(ctx context.Context, id string) (string, error)
	// SaveBatch stores either all urls or none of them.
	SaveBatch(ctx context.Context, urls []model.URL) error
	// GetShortURLByOriginalURL returns the short ID for an original URL.
	GetShortURLByOriginalURL(ctx context.Context, originalURL string) (string, error)
	// GetURLsByUserID returns the user's URLs that are not deleted.
	GetURLsByUserID(ctx context.Context, userID string) ([]model.URL, error)
}

// Shortener shortens URLs and resolves short IDs.
type Shortener struct {
	repo    Repository
	baseURL string
}

// NewShortener returns a Shortener that stores URLs in repo and builds short URLs
// from baseURL. Trailing slashes in baseURL are ignored.
func NewShortener(repo Repository, baseURL string) *Shortener {
	return &Shortener{
		repo:    repo,
		baseURL: strings.TrimRight(baseURL, "/"),
	}
}

// Shorten stores url on behalf of userID and returns its full short URL. If url
// has already been shortened, it returns the existing short URL together with
// ErrConflict.
func (s *Shortener) Shorten(ctx context.Context, url string, userID string) (string, error) {
	if url == "" {
		return "", ErrIncorrectInput
	}
	for range maxIDGenerateRetries {
		id, err := generateID()
		if err != nil {
			return "", err
		}
		err = s.repo.Save(ctx, model.URL{ShortID: id, OriginalURL: url, UserID: userID})
		if errors.Is(err, repository.ErrAlreadyExists) {
			continue
		}
		if errors.Is(err, repository.ErrConflict) {
			existing, err := s.GetShortURLByOriginalURL(ctx, url)
			if err != nil {
				return "", err
			}
			return existing, ErrConflict
		}
		if err != nil {
			return "", err
		}
		return s.baseURL + "/" + id, nil
	}
	return "", ErrIDGeneration
}

// Expand returns the original URL for the short ID. It returns ErrDeleted if the
// URL has been deleted; other storage errors are returned as is.
func (s *Shortener) Expand(ctx context.Context, id string) (string, error) {
	if id == "" {
		return "", ErrIncorrectInput
	}
	originalURL, err := s.repo.Load(ctx, id)
	if errors.Is(err, repository.ErrDeleted) {
		return "", ErrDeleted
	}
	if err != nil {
		return "", err
	}
	return originalURL, nil
}

// ShortenBatch shortens batchItems on behalf of userID and returns the results in
// the same order. The bool result reports whether any of the URLs had already been
// shortened; such items get their existing short URLs. An empty batch or an empty
// URL results in ErrIncorrectInput.
func (s *Shortener) ShortenBatch(ctx context.Context, batchItems []model.BatchItem, userID string) ([]model.BatchResult, bool, error) {
	if !isValid(batchItems) {
		return nil, false, ErrIncorrectInput
	}
	for range maxIDGenerateRetries {
		ids := make(map[string]string, len(batchItems))
		var conflict bool
		var urls []model.URL
		for _, item := range batchItems {
			if _, ok := ids[item.OriginalURL]; ok {
				continue
			}
			existing, err := s.repo.GetShortURLByOriginalURL(ctx, item.OriginalURL)
			if err == nil {
				ids[item.OriginalURL] = existing
				conflict = true
				continue
			}
			if !errors.Is(err, repository.ErrNotFound) {
				return nil, false, err
			}
			id, err := generateID()
			if err != nil {
				return nil, false, err
			}
			ids[item.OriginalURL] = id
			urls = append(urls, model.URL{ShortID: id, OriginalURL: item.OriginalURL, UserID: userID})
		}
		err := s.repo.SaveBatch(ctx, urls)
		if errors.Is(err, repository.ErrAlreadyExists) || errors.Is(err, repository.ErrConflict) {
			continue
		}
		if err != nil {
			return nil, false, err
		}
		results := make([]model.BatchResult, len(batchItems))
		for i, item := range batchItems {
			results[i] = model.BatchResult{
				CorrelationID: item.CorrelationID,
				ShortURL:      s.baseURL + "/" + ids[item.OriginalURL],
			}
		}
		return results, conflict, nil
	}
	return nil, false, ErrIDGeneration
}

// GetShortURLByOriginalURL returns the full short URL for originalURL.
func (s *Shortener) GetShortURLByOriginalURL(ctx context.Context, originalURL string) (string, error) {
	if originalURL == "" {
		return "", ErrIncorrectInput
	}
	shortURL, err := s.repo.GetShortURLByOriginalURL(ctx, originalURL)
	if err != nil {
		return "", err
	}
	return s.baseURL + "/" + shortURL, nil
}

// GetUserURLs returns the URLs shortened by the user, except deleted ones.
func (s *Shortener) GetUserURLs(ctx context.Context, userID string) ([]model.UserURL, error) {
	if userID == "" {
		return nil, ErrIncorrectInput
	}
	urls, err := s.repo.GetURLsByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	result := make([]model.UserURL, len(urls))
	for i, u := range urls {
		result[i] = model.UserURL{
			ShortURL:    s.baseURL + "/" + u.ShortID,
			OriginalURL: u.OriginalURL,
		}
	}
	return result, nil
}

func generateID() (string, error) {
	buf := make([]byte, idLength)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	for i, b := range buf {
		buf[i] = alphabet[int(b)%len(alphabet)]
	}
	return string(buf), nil
}

func isValid(request []model.BatchItem) bool {
	if len(request) == 0 {
		return false
	}
	for _, item := range request {
		if strings.TrimSpace(item.OriginalURL) == "" {
			return false
		}
	}
	return true
}
