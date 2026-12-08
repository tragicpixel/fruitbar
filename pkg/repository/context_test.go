package repository_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/tragicpixel/fruitbar/pkg/repository"
)

func TestDatabaseContextKeepsCallerCancellationAndEarlierDeadline(t *testing.T) {
	parent, cancelParent := context.WithDeadline(context.Background(), time.Now().Add(time.Second))
	defer cancelParent()
	ctx, cancel := repository.DatabaseContext(parent)
	defer cancel()
	want, _ := parent.Deadline()
	got, ok := ctx.Deadline()
	if !ok || !got.Equal(want) {
		t.Fatal("database operation extended its caller's deadline")
	}
	cancelParent()
	if !errors.Is(ctx.Err(), context.Canceled) {
		t.Fatal("database operation lost caller cancellation")
	}
}

func TestDatabaseContextBoundsCallsWithoutCallerDeadline(t *testing.T) {
	started := time.Now()
	ctx, cancel := repository.DatabaseContext(context.Background())
	defer cancel()
	deadline, ok := ctx.Deadline()
	if !ok || deadline.Before(started.Add(repository.DatabaseTimeout)) || deadline.After(time.Now().Add(repository.DatabaseTimeout)) {
		t.Fatal("database operation has no bounded timeout")
	}
}

func TestContextErrorPreservesSuccessfulAndUnrelatedResults(t *testing.T) {
	operationErr := errors.New("database operation failed")
	if got := repository.ContextError(context.Background(), operationErr); got != operationErr {
		t.Fatal("uncanceled operation lost its original error")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if got := repository.ContextError(ctx, nil); got != nil {
		t.Fatal("late cancellation changed a successful operation into a failure")
	}
	if got := repository.ContextError(ctx, operationErr); !errors.Is(got, context.Canceled) {
		t.Fatal("failed operation did not report caller cancellation")
	}
	expired, stop := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer stop()
	if got := repository.ContextError(expired, operationErr); !errors.Is(got, context.DeadlineExceeded) {
		t.Fatal("failed operation did not report its expired deadline")
	}
}
