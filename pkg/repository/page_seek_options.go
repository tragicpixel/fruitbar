package repository

// PageSeekOptions combines collection filters with either offset or legacy ID pagination.
type PageSeekOptions struct {
	// The maximum number of records to return.
	RecordLimit int `json:"limit"`
	// The ID to begin the seek operation from.
	StartId uint `json:"startid"`
	// The direction to move away from the starting Id.
	Direction string `json:"direction"`
	// OwnerID scopes order queries before counting or pagination; nil means all owners.
	OwnerID *uint  `json:"-"`
	Offset  int    `json:"offset"`
	Sort    string `json:"sort"`
	Order   string `json:"order"`
	Search  string `json:"q"`
	Role    string `json:"role"`
}

const (
	SeekDirectionAfter  = "after"
	SeekDirectionBefore = "before"
	SeekDirectionNone   = "none"
)
