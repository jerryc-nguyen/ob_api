package apperr

import "errors"

type Kind uint8

const (
	KindInternal Kind = iota
	KindBadRequest
	KindUnauthorized
	KindForbidden
	KindNotFound
	KindConflict
	KindValidation
	KindServiceUnavailable
)

type AppError struct {
	Kind    Kind
	Message string
	Err     error
}

func (e *AppError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	if e.Err != nil {
		return e.Err.Error()
	}
	return "application error"
}

func (e *AppError) Unwrap() error {
	return e.Err
}

func As(err error) (*AppError, bool) {
	var target *AppError
	if errors.As(err, &target) {
		return target, true
	}
	return nil, false
}

func BadRequest(msg string, err error) error {
	return &AppError{Kind: KindBadRequest, Message: msg, Err: err}
}

func Unauthorized(msg string, err error) error {
	return &AppError{Kind: KindUnauthorized, Message: msg, Err: err}
}

func Forbidden(msg string, err error) error {
	return &AppError{Kind: KindForbidden, Message: msg, Err: err}
}

func NotFound(msg string, err error) error {
	return &AppError{Kind: KindNotFound, Message: msg, Err: err}
}

func Conflict(msg string, err error) error {
	return &AppError{Kind: KindConflict, Message: msg, Err: err}
}

func Validation(msg string, err error) error {
	return &AppError{Kind: KindValidation, Message: msg, Err: err}
}

func Internal(msg string, err error) error {
	return &AppError{Kind: KindInternal, Message: msg, Err: err}
}

func ServiceUnavailable(msg string, err error) error {
	return &AppError{Kind: KindServiceUnavailable, Message: msg, Err: err}
}
