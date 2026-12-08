package repository

import (
	"strings"
	"testing"
)

func TestValidIdempotencyKey(t *testing.T) {
	for _, key := range []string{"3f8dece1-1f60-4d24-85ab-8dd455513f83", "client:order_1.retry-2", strings.Repeat("a", 128)} {
		if !ValidIdempotencyKey(key) {
			t.Errorf("rejected valid key %q", key)
		}
	}
	for _, key := range []string{"", "has space", "one,two", "unicode-é", "line\nbreak", strings.Repeat("a", 129)} {
		if ValidIdempotencyKey(key) {
			t.Errorf("accepted invalid key %q", key)
		}
	}
}
