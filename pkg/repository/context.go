package repository

import (
	"context"
	"time"
)

// DatabaseTimeout bounds one repository operation, including its entire
// transaction. A caller's earlier deadline or cancellation still takes priority.
const DatabaseTimeout = 3 * time.Second

// DatabaseContext starts one operation budget without extending its parent.
func DatabaseContext(parent context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(parent, DatabaseTimeout)
}

// ContextError makes driver-specific cancellation and failed-commit errors
// recognizable to callers. Call it before releasing the operation's context.
// A successful operation stays successful even when the context is canceled
// just after its commit.
func ContextError(ctx context.Context, err error) error {
	if err != nil && ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}
