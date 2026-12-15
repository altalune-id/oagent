package admin

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"altalune.id/oagent/internal/kernel/limits"
	"altalune.id/oagent/internal/kernel/tenant"
)

// Service runs platform administration as the system actor.
type Service struct {
	limits Limits
	refs   Refs
}

// NewService builds a Service over the limits feature and the public id lookups.
func NewService(l Limits, refs Refs) *Service {
	return &Service{limits: l, refs: refs}
}

// ListLimits returns plan's limits (the default plan when empty) and every override.
func (s *Service) ListLimits(ctx context.Context, plan string) (LimitList, error) {
	if plan == "" {
		plan = limits.DefaultPlan
	}
	entries, err := s.limits.ListPlan(ctx, plan)
	if err != nil {
		return LimitList{}, err
	}
	stored := make(map[limits.Key]int64, len(entries))
	for _, e := range entries {
		stored[e.Key] = e.Value
	}
	out := LimitList{Plan: plan}
	for _, d := range limits.Catalogue() {
		def, err := s.limits.Default(d.Key)
		if err != nil {
			return LimitList{}, err
		}
		row := LimitRow{Key: string(d.Key), Subject: string(d.Subject), Default: def, Effective: def}
		if v, ok := stored[d.Key]; ok {
			row.Plan, row.Effective = &v, v
		}
		out.Limits = append(out.Limits, row)
	}
	overrides, err := s.limits.ListOverrides(ctx)
	if err != nil {
		return LimitList{}, err
	}
	for _, o := range overrides {
		id, err := s.publicID(ctx, o.Subject)
		if err != nil {
			return LimitList{}, fmt.Errorf("admin: name %s %s: %w", o.Subject.Kind, o.Subject.ID, err)
		}
		out.Overrides = append(out.Overrides, OverrideRow{SubjectKind: string(o.Subject.Kind), SubjectID: id, Key: string(o.Key), Value: o.Value})
	}
	return out, nil
}

// SetLimit sets key for t and returns the key's entry and the value that now applies to t.
func (s *Service) SetLimit(ctx context.Context, t Target, key string, value int64) (limits.Def, int64, error) {
	def, ok := limits.Lookup(limits.Key(key))
	if !ok {
		return limits.Def{}, 0, &limits.InvalidTargetError{Key: limits.Key(key), Reason: limits.TargetUnknownKey}
	}
	if t.Plan != "" {
		if err := s.limits.SetPlan(ctx, t.Plan, def.Key, value, uuid.Nil); err != nil {
			return limits.Def{}, 0, err
		}
		return def, value, nil
	}
	ctx, sub, err := s.subject(ctx, t, def.Key)
	if err != nil {
		return limits.Def{}, 0, err
	}
	if err := s.limits.SetOverride(ctx, sub, def.Key, value, uuid.Nil); err != nil {
		return limits.Def{}, 0, err
	}
	v, err := s.limits.Effective(ctx, def.Key, sub)
	return def, v, err
}

// UnsetLimit removes t's value for key and returns the key's entry and the value that now applies to t.
func (s *Service) UnsetLimit(ctx context.Context, t Target, key string) (limits.Def, int64, error) {
	def, ok := limits.Lookup(limits.Key(key))
	if !ok {
		return limits.Def{}, 0, &limits.InvalidTargetError{Key: limits.Key(key), Reason: limits.TargetUnknownKey}
	}
	if t.Plan != "" {
		if err := s.limits.ClearPlan(ctx, t.Plan, def.Key); err != nil {
			return limits.Def{}, 0, err
		}
		v, err := s.limits.Default(def.Key)
		return def, v, err
	}
	ctx, sub, err := s.subject(ctx, t, def.Key)
	if err != nil {
		return limits.Def{}, 0, err
	}
	if err := s.limits.ClearOverride(ctx, sub, def.Key); err != nil {
		return limits.Def{}, 0, err
	}
	v, err := s.limits.Effective(ctx, def.Key, sub)
	return def, v, err
}

func (s *Service) subject(ctx context.Context, t Target, key limits.Key) (context.Context, limits.Subject, error) {
	switch {
	case t.OrgID != "":
		id, ok, err := s.refs.OrgID(ctx, t.OrgID)
		if err != nil || !ok {
			return ctx, limits.Subject{}, notFound("organization", err)
		}
		return tenant.WithOrg(ctx, id), limits.Subject{Kind: limits.SubjectOrg, ID: id}, nil
	case t.UserID != "":
		id, ok, err := s.refs.UserID(ctx, t.UserID)
		if err != nil || !ok {
			return ctx, limits.Subject{}, notFound("user", err)
		}
		return ctx, limits.Subject{Kind: limits.SubjectUser, ID: id}, nil
	case t.ProjectID != "":
		id, orgID, ok, err := s.refs.ProjectID(ctx, t.ProjectID)
		if err != nil || !ok {
			return ctx, limits.Subject{}, notFound("project", err)
		}
		return tenant.WithOrg(ctx, orgID), limits.Subject{Kind: limits.SubjectProject, ID: id}, nil
	}
	return ctx, limits.Subject{}, &limits.InvalidTargetError{Key: key, Reason: limits.TargetSubject}
}

func notFound(kind string, err error) error {
	if err != nil {
		return err
	}
	return &TargetNotFoundError{Kind: kind}
}

func (s *Service) publicID(ctx context.Context, sub limits.Subject) (string, error) {
	switch sub.Kind {
	case limits.SubjectOrg:
		return s.refs.OrgPublicID(ctx, sub.ID)
	case limits.SubjectUser:
		return s.refs.UserPublicID(ctx, sub.ID)
	default:
		return s.refs.ProjectPublicID(ctx, sub.ID)
	}
}
