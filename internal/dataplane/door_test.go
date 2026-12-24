package dataplane_test

import (
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/apperror"
	"altalune.id/oagent/internal/dataplane"
	"altalune.id/oagent/internal/kernel/session"
	"altalune.id/oagent/internal/kernel/tenant"
	"altalune.id/oagent/internal/testutil/fakes"
	"altalune.id/oagent/scope"
)

type refusal struct {
	status    int
	code      apperror.Code
	metaKey   string
	metaValue string
}

func assertRefusal(t *testing.T, want refusal, resp result) {
	t.Helper()
	require.Equal(t, want.status, resp.StatusCode, resp.Body)
	code, meta := errorCode(t, resp)
	assert.Equal(t, want.code, code)
	if want.metaKey != "" {
		assert.Equal(t, want.metaValue, meta[want.metaKey], meta)
	}
}

const badBody = `{"threadId":`

func TestDoor_TwoFaultOrder(t *testing.T) {
	tp := newTryPlane(t)
	badUser := []string{dataplane.UserHeader, "has space"}
	for name, c := range map[string]struct {
		do   func(t *testing.T) result
		want refusal
	}{
		"key: unknown key and bad body": {
			func(t *testing.T) result { return tp.post(t, "oak_unknown", "AGENTpub", badBody) },
			refusal{status: http.StatusUnauthorized, code: apperror.CodeUnauthenticated},
		},
		"key: unknown agent and bad user": {
			func(t *testing.T) result { return tp.post(t, orgKey, "NOPE", badBody, badUser...) },
			refusal{status: http.StatusNotFound, code: apperror.CodeAgentNotFound},
		},
		"key: no run:create and bad user": {
			func(t *testing.T) result { return tp.post(t, readOnlyKey, "AGENTpub", badBody, badUser...) },
			refusal{http.StatusForbidden, apperror.CodeForbidden, "permission", scope.RunCreate},
		},
		"key: bad body and unpublished agent": {
			func(t *testing.T) result { return tp.post(t, orgKey, "DRAFTpub", badBody) },
			refusal{http.StatusBadRequest, apperror.CodeValidation, "field", "body"},
		},
		"key: bad user and missing run": {
			func(t *testing.T) result {
				return tp.call(t, http.MethodGet, orgKey, runPath("nope"), badUser...)
			},
			refusal{http.StatusBadRequest, apperror.CodeValidation, "field", dataplane.UserHeader},
		},
		"try: signed out and bad body": {
			func(t *testing.T) result { return tp.do(t, "", http.MethodPost, "/agents/AGENTpub/try/runs", badBody) },
			refusal{status: http.StatusUnauthorized, code: apperror.CodeUnauthenticated},
		},
		"try: no run:create and bad body": {
			func(t *testing.T) result {
				return tp.do(t, viewer, http.MethodPost, "/agents/AGENTpub/try/runs", badBody)
			},
			refusal{http.StatusForbidden, apperror.CodeForbidden, "permission", scope.RunCreate},
		},
		"try: unreached agent and bad page": {
			func(t *testing.T) result {
				return tp.do(t, stranger, http.MethodGet, "/agents/AGENTpub/try/threads/t/messages?limit=0", "")
			},
			refusal{status: http.StatusNotFound, code: apperror.CodeAgentNotFound},
		},
	} {
		t.Run(name, func(t *testing.T) { assertRefusal(t, c.want, c.do(t)) })
	}
}

func TestDoor_ActorErrorBeforeBodyError(t *testing.T) {
	p := newPlane(t, 4)
	badUser := []string{dataplane.UserHeader, "has space"}
	for name, c := range map[string]struct {
		do   func(t *testing.T) result
		want refusal
	}{
		"bad body and bad user": {
			func(t *testing.T) result { return p.post(t, orgKey, "AGENTpub", badBody, badUser...) },
			refusal{http.StatusBadRequest, apperror.CodeValidation, "field", dataplane.UserHeader},
		},
		"bad body and a personal key naming a user": {
			func(t *testing.T) result {
				return p.post(t, personalKey, "AGENTpub", badBody, dataplane.UserHeader, "bob")
			},
			refusal{http.StatusForbidden, apperror.CodeForbidden, "permission", dataplane.UserHeader},
		},
		"bad page and bad user": {
			func(t *testing.T) result {
				return p.call(t, http.MethodGet, orgKey, "/api/v1/agents/AGENTpub/threads/t/messages?limit=0", badUser...)
			},
			refusal{http.StatusBadRequest, apperror.CodeValidation, "field", dataplane.UserHeader},
		},
	} {
		t.Run(name, func(t *testing.T) { assertRefusal(t, c.want, c.do(t)) })
	}
}

const aliceKey = "oak_alice"

func newSharedActorPlane(t *testing.T) *tryPlane {
	t.Helper()
	var bound keys
	tp := newTryPlane(t, func(d *dataplane.Deps) { bound = d.Keys.(keys) })
	bound[aliceKey] = session.Principal{
		KeyID: uuid.New(), Source: session.SourceAPIKey, Scopes: []string{"*"}, ActiveOrgID: tp.org,
		AllProjects: true, OwnerID: tp.members[alice].UserID,
	}
	return tp
}

func TestDoor_KeyCannotReachTryRun(t *testing.T) {
	tp := newSharedActorPlane(t)
	tp.reply(t)
	require.Equal(t, http.StatusOK, tp.do(t, alice, http.MethodPost, "/agents/AGENTpub/try/runs", body("try-1", "hello")).StatusCode)
	r := tp.settled(t)

	for name, resp := range map[string]result{
		"get":      tp.call(t, http.MethodGet, aliceKey, runPath(r.PublicID)),
		"cancel":   tp.call(t, http.MethodPost, aliceKey, runPath(r.PublicID)+"/cancel"),
		"messages": tp.call(t, http.MethodGet, aliceKey, "/api/v1/agents/AGENTpub/threads/try-1/messages"),
	} {
		assert.Equal(t, http.StatusNotFound, resp.StatusCode, "%s: %s", name, resp.Body)
	}
}

func TestDoor_TryCannotReachKeyRun(t *testing.T) {
	tp := newSharedActorPlane(t)
	tp.reply(t)
	require.Equal(t, http.StatusOK, tp.post(t, aliceKey, "AGENTpub", body("api-1", "hello")).StatusCode)
	r := tp.settled(t)

	cancel := tp.do(t, alice, http.MethodPost, "/agents/AGENTpub/try/runs/"+r.PublicID+"/cancel", "")
	assert.Equal(t, http.StatusNotFound, cancel.StatusCode, cancel.Body)
	messages := tp.do(t, alice, http.MethodGet, "/agents/AGENTpub/try/threads/api-1/messages", "")
	assert.Equal(t, http.StatusNotFound, messages.StatusCode, messages.Body)
}

func TestDoor_WidgetLookingUserStaysAnAPIUser(t *testing.T) {
	p := newPlane(t, 4)
	p.rt.Replies = []fakes.RuntimeReply{{Stream: runtimeStream(t, "plain_reply")}}
	other := dataplane.Actor{Kind: "widget_anon", Value: "x"}
	visitor, err := p.eu.Upsert(t.Context(), p.project, other)
	require.NoError(t, err)

	resp := p.post(t, orgKey, "AGENTpub", body("t1", "hello"), dataplane.UserHeader, "widget_anon:x")
	require.Equal(t, http.StatusOK, resp.StatusCode, resp.Body)
	r := p.settled(t)

	stored, ok, err := p.eu.Find(t.Context(), p.project, apiUser("widget_anon:x"))
	require.NoError(t, err)
	require.True(t, ok, "stored as an api_user")
	assert.NotEqual(t, visitor, stored)
	th, err := p.store.Thread(tenant.Into(t.Context(), tenant.Context{OrgID: p.org, ProjectID: p.project}), r.ThreadID)
	require.NoError(t, err)
	assert.Equal(t, stored, th.ActorEndUserID)
	assert.Len(t, p.eu.ids, 2, "the header made no identity of another kind")
}
