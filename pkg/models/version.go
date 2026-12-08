package models

import "fmt"

// MaxVersion keeps version values exact in browser JSON clients.
const MaxVersion int64 = 9007199254740991

func ValidateVersion(version int64) error {
	if version < 1 || version > MaxVersion {
		return fmt.Errorf("version must be an integer from 1 to %d", MaxVersion)
	}
	return nil
}
