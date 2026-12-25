package auth

import (
	"context"
	"fmt"
)

type ctxKey struct{}

// WithUserID returns a copy of ctx that carries userID.
func WithUserID(ctx context.Context, userID string) context.Context {
	return context.WithValue(ctx, ctxKey{}, userID)
}

// UserIDFromContext returns the user ID stored by WithUserID. The error is
// ErrUserIDNotFound, ErrUserIDInvalidType or ErrEmptyUserID.
func UserIDFromContext(ctx context.Context) (string, error) {
	v := ctx.Value(ctxKey{})
	if v == nil {
		return "", ErrUserIDNotFound
	}
	id, ok := v.(string)
	if !ok {
		return "", fmt.Errorf("%w: got %T", ErrUserIDInvalidType, v)
	}
	if id == "" {
		return "", ErrEmptyUserID
	}
	return id, nil
}
