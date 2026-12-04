package httpserver

import (
	"encoding/json"
	"errors"
	"net/http"

	pkgErr "golang-rest-api/pkg/error"
)

type SuccessResponse struct {
	Message    string `json:"message,omitempty"`
	Data       any    `json:"data,omitempty"`
	Meta       any    `json:"meta,omitempty"`
	HTTPStatus int    `json:"http_status"`
}

type ErrorResponse struct {
	Message    string `json:"message,omitempty"`
	HTTPStatus int    `json:"http_status"`
	ErrorCode  string `json:"error_code"`
}

type JSONResponse struct {
	HTTPStatus int
	Value      any
}

func WriteSuccess(w http.ResponseWriter, response SuccessResponse) error {
	return WriteJSON(w, JSONResponse{HTTPStatus: response.HTTPStatus, Value: response})
}

func WriteMessage(w http.ResponseWriter, response SuccessResponse) error {
	return WriteJSON(w, JSONResponse{HTTPStatus: response.HTTPStatus, Value: response})
}

func WriteError(w http.ResponseWriter, err error) {
	resp := ErrorResponse{HTTPStatus: http.StatusInternalServerError, ErrorCode: "INTERNAL_SERVER_ERROR", Message: err.Error()}
	var custom pkgErr.CustomError
	if errors.As(err, &custom) {
		resp.ErrorCode, resp.HTTPStatus = custom.GetErrorCode(), custom.GetStatusCode()
	}
	_ = WriteJSON(w, JSONResponse{HTTPStatus: resp.HTTPStatus, Value: resp})
}

func WriteJSON(w http.ResponseWriter, response JSONResponse) error {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(response.HTTPStatus)
	return json.NewEncoder(w).Encode(response.Value)
}

func DecodeJSON(r *http.Request, dst any) error {
	return json.NewDecoder(r.Body).Decode(dst)
}
