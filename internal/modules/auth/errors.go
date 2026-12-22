package auth

import "errors"

var (
	ErrUserNotFound = errors.New("user not found")
	ErrInvalidOAuth = errors.New("invalid oauth credentials")
)
