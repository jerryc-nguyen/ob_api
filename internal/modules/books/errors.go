package books

import "errors"

var (
	ErrBookNotFound     = errors.New("book not found")
	ErrUserBookNotFound = errors.New("user book not found")
	ErrNotBookOwner     = errors.New("not book owner")
)
