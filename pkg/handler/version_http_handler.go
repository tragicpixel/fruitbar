package handler

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"

	"github.com/tragicpixel/fruitbar/pkg/models"
)

// deleteVersion requires one explicit precondition rather than deleting a
// revision the caller has never seen. ParseQuery also rejects malformed escapes.
func deleteVersion(r *http.Request) (int64, error) {
	query, err := url.ParseQuery(r.URL.RawQuery)
	values := query["version"]
	invalid := fmt.Errorf("version must appear once and be an integer from 1 to %d", models.MaxVersion)
	if err != nil || len(values) != 1 || values[0] == "" {
		return 0, invalid
	}
	for _, digit := range values[0] {
		if digit < '0' || digit > '9' {
			return 0, invalid
		}
	}
	version, err := strconv.ParseInt(values[0], 10, 64)
	if err != nil || models.ValidateVersion(version) != nil {
		return 0, invalid
	}
	return version, nil
}
