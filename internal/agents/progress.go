package agents

import (
	"context"
	"time"
)

// Progress contains bounded safe evidence, never unparsed native tool payloads.
type Progress struct {
	EventCount int
	Logs       string
}
type progressKey struct{}

// WithProgress attaches a best-effort, short-running observer to an owned run.
// The observer must not block indefinitely; runners throttle persistence.
func WithProgress(ctx context.Context, observer func(Progress)) context.Context {
	return context.WithValue(ctx, progressKey{}, observer)
}

type progressReporter struct {
	observer func(Progress)
	last     time.Time
}

func progressFor(ctx context.Context) progressReporter {
	observer, _ := ctx.Value(progressKey{}).(func(Progress))
	return progressReporter{observer: observer}
}
func (r *progressReporter) report(p Progress, force bool) {
	if r.observer == nil {
		return
	}
	now := time.Now()
	if !force && !r.last.IsZero() && now.Sub(r.last) < 500*time.Millisecond {
		return
	}
	r.last = now
	r.observer(p)
}
