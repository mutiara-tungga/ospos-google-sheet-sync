package error

import (
	"context"
	"errors"
	"net/http"

	"golang-rest-api/pkg/log"
)

type CustomError struct {
	message       string
	errorCode     string
	statusCode    int
	originalError error
}

type CustomErrorParams struct {
	Message    string
	ErrorCode  string
	StatusCode int
}

func (err CustomError) Error() string {
	return err.message
}

func (err CustomError) OriginalError() error {
	return err.originalError
}

// Unwrap exposes the original cause to errors.Is and errors.As.
func (err CustomError) Unwrap() error {
	return err.originalError
}

// OriginalError returns the deepest cause in an error chain.
func OriginalError(err error) error {
	if err == nil {
		return nil
	}

	var customErr CustomError
	if errors.As(err, &customErr) && customErr.OriginalError() != nil {
		return OriginalError(customErr.OriginalError())
	}
	if cause := errors.Unwrap(err); cause != nil {
		return OriginalError(cause)
	}
	return err
}

func (err CustomError) GetStatusCode() int {
	return err.statusCode
}

func (err CustomError) GetErrorCode() string {
	return err.errorCode
}

func NewCustomError(params CustomErrorParams) CustomError {
	return CustomError{
		message:    params.Message,
		statusCode: params.StatusCode,
		errorCode:  params.ErrorCode,
	}
}

func NewCustomErrWithOriginalErr(
	customErr CustomError,
	originalErr error,
) CustomError {
	return CustomError{
		message:       customErr.message,
		statusCode:    customErr.statusCode,
		errorCode:     customErr.errorCode,
		originalError: originalErr,
	}
}

type WrapAndLogParams struct {
	Context       context.Context
	CustomError   CustomError
	OriginalError error
}

// WrapAndLog adds a domain error around the original cause and logs that cause.
func WrapAndLog(params WrapAndLogParams) CustomError {
	wrappedErr := NewCustomErrWithOriginalErr(params.CustomError, params.OriginalError)
	log.Error(params.Context, wrappedErr.Error(), params.OriginalError)
	return wrappedErr
}

// NewInternalError creates a reusable internal error template.
func NewInternalError(message, errorCode string) CustomError {
	return NewCustomError(CustomErrorParams{
		Message:    message,
		ErrorCode:  errorCode,
		StatusCode: http.StatusInternalServerError,
	})
}
