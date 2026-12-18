package org_test

import (
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/internal/kernel/audit"
	"altalune.id/oagent/internal/org"
	"altalune.id/oagent/internal/testutil/fakes"
)

func TestOrgUpdate_Audits(t *testing.T) {
	o, err := org.NewOrg("acme", "Acme", uuid.New())
	require.NoError(t, err)
	a := &fakes.Auditor{}
	svc := org.NewService(&fakes.OrgStore{Org: o}, fakes.Transactor{}, testUnexpected()).WithAuditor(a)

	_, err = svc.Update(t.Context(), o.ID, "Acme Two", "acme")
	require.NoError(t, err)
	assert.Equal(t, audit.Event{OrgID: o.ID, Action: "org.updated", TargetKind: "org", TargetID: o.PublicID,
		Detail: map[string]string{"name": "Acme Two", "from_name": "Acme", "to_name": "Acme Two"}}, a.Last())

	_, err = svc.Update(t.Context(), o.ID, "Acme Two", "acme-two")
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"name": "Acme Two", "from_slug": "acme", "to_slug": "acme-two"}, a.Last().Detail)

	_, err = svc.Update(t.Context(), o.ID, "Acme Two", "acme-two")
	require.NoError(t, err)
	assert.Len(t, a.Events, 2, "no change records nothing")
}

func TestOrgUpdate_AuditFailureFailsTheChange(t *testing.T) {
	o, err := org.NewOrg("acme", "Acme", uuid.New())
	require.NoError(t, err)
	store := &fakes.OrgStore{Org: o}
	svc := org.NewService(store, fakes.Transactor{}, testUnexpected()).WithAuditor(&fakes.Auditor{Err: errors.New("down")})
	_, err = svc.Update(t.Context(), o.ID, "Acme Two", "acme")
	require.Error(t, err)
}
