package admin

import (
	"context"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"altalune.id/oagent/apperror"
	"altalune.id/oagent/internal/auth"
	"altalune.id/oagent/internal/kernel/audit"
	"altalune.id/oagent/internal/kernel/authn"
	"altalune.id/oagent/internal/kernel/session"
	"altalune.id/oagent/internal/kernel/tenant"
	"altalune.id/oagent/internal/org"
	"altalune.id/oagent/internal/org/member"
	"altalune.id/oagent/mailer"
)

const maxSupportReason = 500

// SupportDeps are the ports support sessions use.
type SupportDeps struct {
	Sessions Sessions
	Ender    SupportEnder
	Members  Memberships
	Orgs     Orgs
	Mail     Mail
	From     string
}

// WithSupport turns on support sessions over d; it needs WithAuditor for the unit of work.
func (s *Service) WithSupport(d SupportDeps) *Service {
	s.support = d
	return s
}

// StartSupport opens a read-only support session in orgID on staff session sid, ending any open one first.
func (s *Service) StartSupport(
	ctx context.Context, sid string, p session.Principal, orgID uuid.UUID, reason string,
) (*session.Support, error) {
	reason, err := supportReason(reason)
	if err != nil {
		return nil, err
	}
	ms, err := s.support.Members.ListByUser(ctx, p.UserID)
	if err != nil {
		return nil, err
	}
	if slices.ContainsFunc(ms, func(m *member.Membership) bool { return m.OrgID == orgID }) {
		return nil, &SupportNotAllowedError{Reason: SupportMember}
	}
	if p.Support != nil {
		if _, err := s.support.Ender.EndSupport(ctx, sid, p.Support, auth.SupportReplaced); err != nil {
			return nil, err
		}
	}
	now := s.now().UTC()
	sup := &session.Support{OrgID: orgID, Reason: reason, Mode: session.SupportRead, ExpiresAt: now.Add(session.SupportTTL)}
	err = s.uow.RunInTx(tenant.Into(ctx, tenant.Context{OrgID: orgID}), func(ctx context.Context) error {
		o, err := s.support.Orgs.Get(ctx, orgID)
		if err != nil {
			return err
		}
		stored, err := s.storeSupport(ctx, sid, func(cur *session.Support) (*session.Support, error) {
			if cur != nil {
				return nil, &SupportExpiredError{}
			}
			return sup, nil
		})
		if err != nil {
			return err
		}
		if err := s.recordSupport(ctx, stored, "support.entered", o.PublicID); err != nil {
			return err
		}
		return s.mailOwners(ctx, orgID, supportNotice(o.Name, stored.Email, reason, now))
	})
	if err != nil {
		return nil, err
	}
	return sup, nil
}

// RenewSupport gives session sid's open support session a new reason and a full hour; SUP003 when none is open.
func (s *Service) RenewSupport(ctx context.Context, sid string, p session.Principal, reason string) (*session.Support, error) {
	if !p.Support.Live(s.now()) {
		return nil, &SupportExpiredError{}
	}
	reason, err := supportReason(reason)
	if err != nil {
		return nil, err
	}
	orgID := p.Support.OrgID
	var renewed *session.Support
	err = s.uow.RunInTx(tenant.Into(ctx, tenant.Context{OrgID: orgID}), func(ctx context.Context) error {
		o, err := s.support.Orgs.Get(ctx, orgID)
		if err != nil {
			return err
		}
		stored, err := s.storeSupport(ctx, sid, func(cur *session.Support) (*session.Support, error) {
			if !cur.Live(s.now()) || cur.OrgID != orgID {
				return nil, &SupportExpiredError{}
			}
			next := *cur
			next.Reason, next.ExpiresAt = reason, s.now().UTC().Add(session.SupportTTL)
			return &next, nil
		})
		if err != nil {
			return err
		}
		renewed = stored.Support
		return s.recordSupport(ctx, stored, "support.renewed", o.PublicID)
	})
	if err != nil {
		return nil, err
	}
	return renewed, nil
}

// SupportOrg loads the org a support session visits, under that org's scope.
func (s *Service) SupportOrg(ctx context.Context, orgID uuid.UUID) (*org.Org, error) {
	return s.support.Orgs.Get(tenant.WithOrg(ctx, orgID), orgID)
}

// ExitSupport ends session sid's open support session, if any.
func (s *Service) ExitSupport(ctx context.Context, sid string, p session.Principal) error {
	if p.Support == nil {
		return nil
	}
	_, err := s.support.Ender.EndSupport(ctx, sid, p.Support, auth.SupportExit)
	return err
}

func (s *Service) storeSupport(
	ctx context.Context, sid string, next func(cur *session.Support) (*session.Support, error),
) (session.Principal, error) {
	stored, ok, err := s.support.Sessions.LoadForUpdate(ctx, sid)
	if err != nil {
		return session.Principal{}, err
	}
	if !ok {
		return session.Principal{}, &authn.UnauthorizedError{}
	}
	if stored.Support, err = next(stored.Support); err != nil {
		return session.Principal{}, err
	}
	return stored, s.support.Sessions.Update(ctx, sid, stored)
}

func (s *Service) recordSupport(ctx context.Context, stored session.Principal, action, orgPublicID string) error {
	sup := stored.Support
	return s.auditor.Record(session.PrincipalInto(ctx, stored), audit.Event{
		OrgID: sup.OrgID, Action: action, TargetKind: "org", TargetID: orgPublicID, Reason: sup.Reason,
		Detail: map[string]string{"mode": string(sup.Mode), "expires_at": sup.ExpiresAt.UTC().Format(time.RFC3339)},
	})
}

func (s *Service) mailOwners(ctx context.Context, orgID uuid.UUID, notice mailer.Message) error {
	members, err := s.support.Members.List(ctx, orgID)
	if err != nil {
		return err
	}
	for _, m := range members {
		if m.Role != member.RoleOwner {
			continue
		}
		msg := notice
		msg.To, msg.From = m.Email, s.support.From
		if _, err := s.support.Mail.Enqueue(ctx, msg); err != nil {
			return err
		}
	}
	return nil
}

func supportReason(raw string) (string, error) {
	reason := strings.TrimSpace(raw)
	if reason == "" {
		return "", apperror.Invalid("reason", apperror.FieldRequired)
	}
	if utf8.RuneCountInString(reason) > maxSupportReason {
		return "", apperror.Invalid("reason", apperror.FieldTooLong)
	}
	return reason, nil
}
