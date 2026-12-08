package handler

import (
	"context"
	"errors"
	"net/http"

	"github.com/tragicpixel/fruitbar/pkg/utils/json"
)

// writeContextError handles timeouts before domain errors or authentication
// failures. Disconnected callers need no response; a write timeout cannot prove
// that the database did not commit, so callers must check before retrying.
func writeContextError(w http.ResponseWriter, r *http.Request, err error) bool {
	if errors.Is(r.Context().Err(), context.Canceled) || errors.Is(err, context.Canceled) {
		return true
	}
	if errors.Is(r.Context().Err(), context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded) {
		json.WriteResponse(w, http.StatusGatewayTimeout, json.Response{Error: &json.ErrorResponse{
			Code: http.StatusGatewayTimeout, Kind: "timeout",
			Message: "The request timed out. Refresh to check whether your changes were saved before trying again.",
		}})
		return true
	}
	return false
}
