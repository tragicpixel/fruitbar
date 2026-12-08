package repository

import "errors"

var ErrConflict = errors.New("record changed; reload the latest version before saving")
