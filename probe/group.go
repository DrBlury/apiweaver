package probe

import (
	"context"
	"errors"
)

// ErrPanic signals that a check panicked. The panic value is intentionally
// omitted since it can contain credentials or implementation details.
var ErrPanic = errors.New("probe panicked")

// Parallel runs independent checks concurrently and cancels the group on
// the first error. Nil checks are ignored. The returned Func can be reused
// by concurrent callers. Each check has a single execution slot, so a driver
// that ignores cancellation cannot accumulate new stuck callbacks on retries.
// Callers should pass a context with a deadline.
func Parallel(checks ...Func) Func {
	guarded := make([]Func, 0, len(checks))
	for _, check := range checks {
		if check != nil {
			guarded = append(guarded, oneAtATime(check))
		}
	}

	return func(ctx context.Context) error {
		ctx, cancel := context.WithCancel(contextOrBackground(ctx))
		defer cancel()
		if err := ctx.Err(); err != nil {
			return err
		}

		// A worker can always deliver its result after the caller has left.
		results := make(chan error, len(guarded))
		for _, run := range guarded {
			go func() { results <- run(ctx) }()
		}
		for range guarded {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case err := <-results:
				if err != nil {
					return err
				}
			}
		}
		return ctx.Err()
	}
}

func oneAtATime(check Func) Func {
	slot := make(chan struct{}, 1)
	return func(ctx context.Context) (err error) {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case slot <- struct{}{}:
		}
		defer func() {
			<-slot
			if recover() != nil {
				err = ErrPanic
			}
		}()
		if err = ctx.Err(); err != nil {
			return err
		}
		return check(ctx)
	}
}
