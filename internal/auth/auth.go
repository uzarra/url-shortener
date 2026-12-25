// Package auth issues and verifies user tokens and carries the user ID in a
// context.
package auth

import (
	"errors"
	"time"
)

// TokenTTL is the default lifetime of a user token.
const TokenTTL = 30 * 24 * time.Hour

// Errors returned by Manager.Parse and UserIDFromContext.
var (
	// ErrInvalidToken means that the token is malformed, expired or has a wrong
	// signature.
	ErrInvalidToken = errors.New("invalid token")
	// ErrNoUserID means that the token is valid but has no valid user ID.
	ErrNoUserID = errors.New("no user ID")
	// ErrUserIDNotFound means that the context carries no user ID.
	ErrUserIDNotFound = errors.New("user ID not found in context")
	// ErrUserIDInvalidType means that the user ID in the context is not a string.
	ErrUserIDInvalidType = errors.New("user ID in context has unexpected type")
	// ErrEmptyUserID means that the user ID in the context is empty.
	ErrEmptyUserID = errors.New("user ID in context is empty")
)

// Manager issues and verifies JWT user tokens signed with HS256.
type Manager struct {
	secret []byte
	ttl    time.Duration
}

// NewManager returns a Manager that signs tokens with secret and issues them
// for the duration ttl.
func NewManager(secret []byte, ttl time.Duration) *Manager {
	return &Manager{
		secret: secret,
		ttl:    ttl,
	}
}
