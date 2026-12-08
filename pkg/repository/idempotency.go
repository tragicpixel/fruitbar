package repository

import (
	"errors"
	"regexp"
)

var (
	ErrIdempotencyConflict    = errors.New("idempotency key was already used for a different order request")
	ErrIdempotencyUnavailable = errors.New("the order created with this idempotency key is no longer available")
	idempotencyKeyPattern     = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,128}$`)
)

// ValidIdempotencyKey accepts bounded ASCII keys without normalizing their case.
func ValidIdempotencyKey(key string) bool {
	return idempotencyKeyPattern.MatchString(key)
}
