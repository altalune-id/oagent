package limits

import (
	"context"
	"fmt"
	"slices"

	"github.com/google/uuid"

	"altalune.id/oagent/internal/kernel/db"
)

// Service resolves and enforces limits.
type Service struct {
	store Store
	cfg   Config
}

// NewService binds the service to its store and deployment config.
func NewService(store Store, cfg Config) *Service {
	return &Service{store: store, cfg: cfg}
}

// Lock takes a row lock on each subject, user then org then project, so concurrent creates serialize; it needs a unit of work on ctx.
func (s *Service) Lock(ctx context.Context, subs ...Subject) error {
	if _, ok := db.CurrentTx(ctx); !ok {
		return &NoUnitOfWorkError{}
	}
	sorted := slices.Clone(subs)
	slices.SortStableFunc(sorted, func(a, b Subject) int { return rank(a.Kind) - rank(b.Kind) })
	if err := s.store.Lock(ctx, sorted); err != nil {
		return fmt.Errorf("limits: lock: %w", err)
	}
	return nil
}

func rank(k SubjectKind) int {
	switch k {
	case SubjectUser:
		return 0
	case SubjectOrg:
		return 1
	default:
		return 2
	}
}

// Check returns a *ReachedError when used is at or past the effective limit for (key, sub).
func (s *Service) Check(ctx context.Context, key Key, sub Subject, used int64) error {
	limit, err := s.Effective(ctx, key, sub)
	if err != nil {
		return err
	}
	if limit == Unlimited || used < limit {
		return nil
	}
	return &ReachedError{Key: key, Max: limit, Reason: ReasonLimit, cloud: s.cfg.Cloud, contact: s.cfg.Contact}
}

// Effective returns the limit for (key, sub): the override, else the plan row, else the mode's default.
func (s *Service) Effective(ctx context.Context, key Key, sub Subject) (int64, error) {
	def, err := s.Default(key)
	if err != nil {
		return 0, err
	}
	v, ok, err := s.store.Resolve(ctx, key, sub)
	if err != nil {
		return 0, fmt.Errorf("limits: resolve %s: %w", key, err)
	}
	if ok {
		return v, nil
	}
	return def, nil
}

// Default returns key's catalogue default for this deployment's mode.
func (s *Service) Default(key Key) (int64, error) {
	def, ok := Lookup(key)
	if !ok {
		return 0, &InvalidTargetError{Key: key, Reason: TargetUnknownKey}
	}
	if s.cfg.Cloud {
		return def.Cloud, nil
	}
	return def.SelfHosted, nil
}

// SetPlan sets key for every subject on plan; Unlimited stores no ceiling.
func (s *Service) SetPlan(ctx context.Context, plan string, key Key, value int64, by uuid.UUID) error {
	if err := planTarget(plan, key); err != nil {
		return err
	}
	if err := s.store.SetPlan(ctx, plan, key, value, by); err != nil {
		return fmt.Errorf("limits: set plan: %w", err)
	}
	return nil
}

// ClearPlan removes plan's value for key, so the mode's default applies.
func (s *Service) ClearPlan(ctx context.Context, plan string, key Key) error {
	if err := planTarget(plan, key); err != nil {
		return err
	}
	if err := s.store.ClearPlan(ctx, plan, key); err != nil {
		return fmt.Errorf("limits: clear plan: %w", err)
	}
	return nil
}

// SetOverride sets key for one subject, ahead of its plan.
func (s *Service) SetOverride(ctx context.Context, sub Subject, key Key, value int64, by uuid.UUID) error {
	if err := subjectTarget(sub, key); err != nil {
		return err
	}
	if err := s.store.SetOverride(ctx, sub, key, value, by); err != nil {
		return fmt.Errorf("limits: set override: %w", err)
	}
	return nil
}

// ClearOverride removes one subject's override for key, so its plan applies.
func (s *Service) ClearOverride(ctx context.Context, sub Subject, key Key) error {
	if err := subjectTarget(sub, key); err != nil {
		return err
	}
	if err := s.store.ClearOverride(ctx, sub, key); err != nil {
		return fmt.Errorf("limits: clear override: %w", err)
	}
	return nil
}

// ListPlan returns plan's stored values.
func (s *Service) ListPlan(ctx context.Context, plan string) ([]PlanEntry, error) {
	if !slices.Contains(Plans(), plan) {
		return nil, &InvalidTargetError{Plan: plan, Reason: TargetUnknownPlan}
	}
	out, err := s.store.ListPlan(ctx, plan)
	if err != nil {
		return nil, fmt.Errorf("limits: list plan: %w", err)
	}
	return out, nil
}

// ListOverrides returns every stored override.
func (s *Service) ListOverrides(ctx context.Context) ([]Override, error) {
	out, err := s.store.ListOverrides(ctx)
	if err != nil {
		return nil, fmt.Errorf("limits: list overrides: %w", err)
	}
	return out, nil
}

func planTarget(plan string, key Key) error {
	if _, ok := Lookup(key); !ok {
		return &InvalidTargetError{Key: key, Reason: TargetUnknownKey}
	}
	if !slices.Contains(Plans(), plan) {
		return &InvalidTargetError{Key: key, Plan: plan, Reason: TargetUnknownPlan}
	}
	return nil
}

func subjectTarget(sub Subject, key Key) error {
	def, ok := Lookup(key)
	if !ok {
		return &InvalidTargetError{Key: key, Reason: TargetUnknownKey}
	}
	if def.Subject != sub.Kind {
		return &InvalidTargetError{Key: key, Reason: TargetSubject}
	}
	return nil
}
