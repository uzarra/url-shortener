package auth

import "uuid"

// NewUserID returns a new random user ID in the UUID format.
func NewUserID() string {
	return uuid.New().String()
}
