package storage

import (
	"context"
	"sync"
)

// LockWriter serializes local transactions that may write the same document.
// Use one dedicated map per group of writers. A caller waiting on another
// writer can cancel without touching the database. Transactions still
// arbitrate between processes and recheck access after the wait.
func LockWriter(ctx context.Context, writers *sync.Map, key string) (release func(), err error) {
	done := make(chan struct{})
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		active, busy := writers.LoadOrStore(key, done)
		if !busy {
			return func() {
				writers.Delete(key)
				close(done)
			}, nil
		}
		select {
		case <-active.(chan struct{}):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}
