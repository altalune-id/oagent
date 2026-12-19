package fakes

import (
	"context"
	"sync"

	"altalune.id/oagent/internal/kernel/limits"
)

// Limits is a limits port double: Check refuses at Max[key] and Lock records the subjects; keys without a Max are unlimited.
type Limits struct {
	mu      sync.Mutex
	Max     map[limits.Key]int64
	Err     error
	Locked  []limits.Subject
	Checked []limits.Key
}

// Lock records subs.
func (f *Limits) Lock(_ context.Context, subs ...limits.Subject) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Locked = append(f.Locked, subs...)
	return f.Err
}

// Check returns a *limits.ReachedError when used is at or past Max[key].
func (f *Limits) Check(_ context.Context, key limits.Key, _ limits.Subject, used int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Checked = append(f.Checked, key)
	if f.Err != nil {
		return f.Err
	}
	if m, ok := f.Max[key]; ok && used >= m {
		return &limits.ReachedError{Key: key, Max: m, Reason: limits.ReasonLimit}
	}
	return nil
}
