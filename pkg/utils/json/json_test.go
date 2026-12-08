package json

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDecodeRejectsMalformedRequests(t *testing.T) {
	tests := []struct {
		name, body, contentType string
		limit, status           int
	}{
		{"valid", `{"name":"apple"}`, "application/json; charset=utf-8", 100, 0},
		{"missing type", `{}`, "", 100, 415},
		{"wrong type", `{}`, "text/plain", 100, 415},
		{"empty", ``, "application/json", 100, 400},
		{"null", `null`, "application/json", 100, 400},
		{"array", `[]`, "application/json", 100, 400},
		{"truncated", `{"name":`, "application/json", 100, 400},
		{"unknown field", `{"password":"secret"}`, "application/json", 100, 400},
		{"wrong field type", `{"name":123}`, "application/json", 100, 400},
		{"multiple objects", `{} {}`, "application/json", 100, 400},
		{"trailing garbage", `{} xyz`, "application/json", 100, 400},
		{"oversized", `{"name":"apple"}`, "application/json", 5, 413},
		{"oversized trailing whitespace", `{}` + strings.Repeat(" ", 100), "application/json", 10, 413},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tc.body))
			req.Header.Set("Content-Type", tc.contentType)
			var dest struct {
				Name string `json:"name"`
			}
			err := Decode(httptest.NewRecorder(), req, &dest, tc.limit)
			if tc.status == 0 {
				if err != nil || dest.Name != "apple" {
					t.Fatalf("decode: %v, %+v", err, dest)
				}
				return
			}
			var malformed *MalformedRequestError
			if !errors.As(err, &malformed) || malformed.Status != tc.status {
				t.Fatalf("expected status %d, got %v", tc.status, err)
			}
		})
	}
}

func TestWriteResponseCommitsJSONHeadersAndHandlesEncodingFailure(t *testing.T) {
	for _, tc := range []struct {
		name   string
		data   interface{}
		status int
	}{
		{"success", Response{Data: "saved"}, http.StatusCreated},
		{"encode failure", make(chan int), http.StatusInternalServerError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			WriteResponse(recorder, http.StatusCreated, tc.data)
			result := recorder.Result()
			if result.StatusCode != tc.status || result.Header.Get("Content-Type") != "application/json" {
				t.Fatalf("bad response: %d %v", result.StatusCode, result.Header)
			}
			if !json.Valid(recorder.Body.Bytes()) {
				t.Fatalf("invalid JSON: %s", recorder.Body.String())
			}
		})
	}
}
