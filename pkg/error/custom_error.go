package error

import (
	"fmt"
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

func (err CustomError) GetStatusCode() int {
	return err.statusCode
}

func (err CustomError) GetErrorCode() string {
	return err.errorCode
}

func NewCustomError(params CustomErrorParams) CustomError {
	return CustomError{
		message:       params.Message,
		statusCode:    params.StatusCode,
		errorCode:     params.ErrorCode,
		originalError: fmt.Errorf("error: %s, code: %s, status code: %d", params.Message, params.ErrorCode, params.StatusCode),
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
