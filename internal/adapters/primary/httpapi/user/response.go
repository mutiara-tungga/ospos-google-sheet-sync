package httpapi

import (
	"errors"
	"net/http"

	service "golang-rest-api/internal/service/user"
	pkgErr "golang-rest-api/pkg/error"
	httpserver "golang-rest-api/pkg/http_server"
)

func writeSuccess(w http.ResponseWriter, response httpserver.SuccessResponse) error {
	return httpserver.WriteSuccess(w, response)
}

func writeMessage(w http.ResponseWriter, response httpserver.SuccessResponse) error {
	return httpserver.WriteMessage(w, response)
}

func writeError(w http.ResponseWriter, err error) {
	httpserver.WriteError(w, err)
}

func decodeJSON(r *http.Request, dst any) error {
	return httpserver.DecodeJSON(r, dst)
}

func mapUserError(err error) error {
	switch {
	case errors.Is(err, service.ErrNotFound):
		return pkgErr.NewCustomErrWithOriginalErr(pkgErr.NewCustomError(pkgErr.CustomErrorParams{
			Message: "error user not found", ErrorCode: "USER_NOT_FOUND", StatusCode: http.StatusNotFound,
		}), err)
	case errors.Is(err, service.ErrDuplicateUsername):
		return pkgErr.NewCustomErrWithOriginalErr(pkgErr.NewCustomError(pkgErr.CustomErrorParams{
			Message: "error duplicate username", ErrorCode: "USER_ERROR_DUPLICATE_USERNAME", StatusCode: http.StatusBadRequest,
		}), err)
	case errors.Is(err, service.ErrWrongPassword):
		return pkgErr.NewCustomErrWithOriginalErr(pkgErr.NewCustomError(pkgErr.CustomErrorParams{
			Message: "error password", ErrorCode: "LOGIN_ERROR_WRONG_PASSWORD", StatusCode: http.StatusBadRequest,
		}), err)
	default:
		return err
	}
}
