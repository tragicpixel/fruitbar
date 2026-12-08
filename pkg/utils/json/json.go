package json

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strings"

	"github.com/tragicpixel/fruitbar/pkg/utils/log"
)

const MAX_CREATE_REQUEST_SIZE_IN_BYTES = 1048576

// Response is the existing API envelope shared by the browser clients.
type Response struct {
	Data  interface{}    `json:"data"`
	Id    string         `json:"id"`
	Token string         `json:"token"`
	Error *ErrorResponse `json:"error"`
}
type ErrorResponse struct {
	Code    int                 `json:"code"`
	Kind    string              `json:"kind,omitempty"`
	Message string              `json:"message"`
	Errors  []ErrorResponseItem `json:"errors"`
}
type ErrorResponseItem struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}
type MalformedRequestError struct {
	Status  int
	Message string
}

func (request *MalformedRequestError) Error() string { return request.Message }

// Encode before committing the status so an encoding failure can still return 500.
func WriteResponse(w http.ResponseWriter, status int, response interface{}) {
	body, err := json.Marshal(response)
	if err != nil {
		log.Error("Failed to encode JSON response")
		status = http.StatusInternalServerError
		body = []byte(`{"error":{"code":500,"message":"Internal server error"}}`)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if status == http.StatusNoContent {
		return
	}
	if _, err := w.Write(append(body, '\n')); err != nil {
		log.Error("Failed to write JSON response")
	}
}

func malformed(err error) error {
	var tooLarge *http.MaxBytesError
	var syntax *json.SyntaxError
	var wrongType *json.UnmarshalTypeError
	switch {
	case errors.As(err, &tooLarge):
		return &MalformedRequestError{http.StatusRequestEntityTooLarge, fmt.Sprintf("request body must not exceed %d bytes", tooLarge.Limit)}
	case errors.Is(err, io.EOF):
		return &MalformedRequestError{http.StatusBadRequest, "request body must not be empty"}
	case errors.As(err, &syntax), errors.Is(err, io.ErrUnexpectedEOF):
		return &MalformedRequestError{http.StatusBadRequest, "request body contains malformed JSON"}
	case errors.As(err, &wrongType):
		return &MalformedRequestError{http.StatusBadRequest, fmt.Sprintf("request body contains an invalid value for %q", wrongType.Field)}
	case strings.HasPrefix(err.Error(), "json: unknown field"):
		return &MalformedRequestError{http.StatusBadRequest, err.Error()}
	default:
		return err
	}
}

// Decode accepts exactly one JSON object with only fields in the destination type.
func Decode(w http.ResponseWriter, r *http.Request, destination interface{}, maxRequestSizeInBytes int) error {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		return &MalformedRequestError{http.StatusUnsupportedMediaType, "Content-Type must be application/json"}
	}
	r.Body = http.MaxBytesReader(w, r.Body, int64(maxRequestSizeInBytes))
	decoder := json.NewDecoder(r.Body)
	var raw json.RawMessage
	if err := decoder.Decode(&raw); err != nil {
		return malformed(err)
	}
	if len(raw) == 0 || raw[0] != '{' {
		return &MalformedRequestError{http.StatusBadRequest, "request body must be a JSON object"}
	}
	var extra json.RawMessage
	if err := decoder.Decode(&extra); err != io.EOF {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return malformed(err)
		}
		return &MalformedRequestError{http.StatusBadRequest, "request body must contain only one JSON object"}
	}
	typedDecoder := json.NewDecoder(bytes.NewReader(raw))
	typedDecoder.DisallowUnknownFields()
	if err := typedDecoder.Decode(destination); err != nil {
		return malformed(err)
	}
	return nil
}

func DecodeAndGetErrorResponse(w http.ResponseWriter, r *http.Request, destination interface{}, maxRequestSizeInBytes int) *Response {
	if err := Decode(w, r, destination, maxRequestSizeInBytes); err != nil {
		var malformedRequest *MalformedRequestError
		if errors.As(err, &malformedRequest) {
			return &Response{Error: &ErrorResponse{Code: malformedRequest.Status, Message: malformedRequest.Message}}
		}
		log.Error("Failed to decode request body")
		return &Response{Error: &ErrorResponse{Code: http.StatusInternalServerError, Message: "Failed to decode request body"}}
	}
	return &Response{}
}
func NewResponseWithError(code int, msg string) Response {
	return Response{Error: &ErrorResponse{Code: code, Message: msg}}
}
func WriteErrorResponse(w http.ResponseWriter, status int, errMsg string, logMsg ...string) {
	if len(logMsg) > 0 {
		log.Error(logMsg)
	} else {
		log.Error(errMsg)
	}
	WriteResponse(w, status, NewResponseWithError(status, errMsg))
}

func WriteEditConflict(w http.ResponseWriter) {
	WriteResponse(w, http.StatusConflict, Response{Error: &ErrorResponse{
		Code: http.StatusConflict, Kind: "edit_conflict", Message: "This record changed since you loaded it. Reload the latest version before saving or deleting.",
	}})
}
