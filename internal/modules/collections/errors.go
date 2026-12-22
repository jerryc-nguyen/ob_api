package collections

import "errors"

var (
	ErrCollectionNotFound = errors.New("collection not found")
	ErrNotCollectionOwner = errors.New("not collection owner")
)
