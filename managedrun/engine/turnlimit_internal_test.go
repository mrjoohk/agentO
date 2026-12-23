package engine

import (
	"context"
	"errors"
	"testing"
	"time"
)

// What stops a turn may hang on the very thing it stops: the step goes on.
func TestWithinGivesUpOnACallThatHangs(t *testing.T) {
	block := make(chan struct{})
	defer close(block)
	start := time.Now()
	err := within(context.Background(), 20*time.Millisecond, func(context.Context) error { <-block; return nil })
	if !errors.Is(err, context.DeadlineExceeded) || time.Since(start) > 5*time.Second {
		t.Fatalf("after %s: %v", time.Since(start), err)
	}
	want := errors.New("refused")
	if err := within(context.Background(), time.Minute, func(context.Context) error { return want }); !errors.Is(err, want) {
		t.Fatalf("got %v", err)
	}
	if err := within(context.Background(), time.Minute, func(context.Context) error { return nil }); err != nil {
		t.Fatal(err)
	}
}
