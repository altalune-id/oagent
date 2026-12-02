package ratelimit

import (
	"context"
	"sync/atomic"
)

type failureNoteKey struct{}

// WithFailureNote returns ctx carrying a note NoteFailedCredential marks, and a func that reports whether it was marked.
func WithFailureNote(ctx context.Context) (noted context.Context, failed func() bool) {
	note := new(atomic.Bool)
	return context.WithValue(ctx, failureNoteKey{}, note), note.Load
}

// NoteFailedCredential marks the request on ctx as refused, so the per-IP gate keeps its token; without a note it does nothing.
func NoteFailedCredential(ctx context.Context) {
	if note, ok := ctx.Value(failureNoteKey{}).(*atomic.Bool); ok {
		note.Store(true)
	}
}
