package controlplane

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/emptypb"

	"altalune.id/oagent/apperror"
	agentv1connect "altalune.id/oagent/gen/go/agent/v1/agentv1connect"
	apikeyv1connect "altalune.id/oagent/gen/go/apikey/v1/apikeyv1connect"
	apperrorv1 "altalune.id/oagent/gen/go/apperror/v1"
	authv1connect "altalune.id/oagent/gen/go/auth/v1/authv1connect"
	invitev1connect "altalune.id/oagent/gen/go/invite/v1/invitev1connect"
	memberv1connect "altalune.id/oagent/gen/go/member/v1/memberv1connect"
	"altalune.id/oagent/internal/kernel/authn"
	"altalune.id/oagent/internal/kernel/authz"
	"altalune.id/oagent/internal/kernel/session"
	"altalune.id/oagent/internal/permission"
	"altalune.id/oagent/scope"
)

type matrixAuthn map[string]session.Principal

func (m matrixAuthn) Authenticate(_ context.Context, c authn.Credential) (session.Principal, error) {
	if p, ok := m[c.Token]; ok {
		return p, nil
	}
	return session.Principal{}, &authn.UnauthorizedError{}
}

func matrixCode(err error) apperror.Code {
	cerr, ok := errors.AsType[*connect.Error](err)
	if !ok {
		return ""
	}
	for _, d := range cerr.Details() {
		v, derr := d.Value()
		if derr != nil {
			continue
		}
		if det, ok := v.(*apperrorv1.ErrorDetail); ok {
			return apperror.Code(det.GetCode())
		}
	}
	return ""
}

func matrixMeta(err error) map[string]string {
	cerr, ok := errors.AsType[*connect.Error](err)
	if !ok {
		return nil
	}
	for _, d := range cerr.Details() {
		v, derr := d.Value()
		if derr != nil {
			continue
		}
		if det, ok := v.(*apperrorv1.ErrorDetail); ok {
			return det.GetMeta()
		}
	}
	return nil
}

func TestNoToken_Matrix(t *testing.T) {
	org := uuid.New()
	var personScopes []string
	for _, n := range scope.Names() {
		if scope.Holds(n, scope.HolderPerson) {
			personScopes = append(personScopes, n)
		}
	}
	creds := matrixAuthn{
		"token":   {Source: session.SourceToken, UserID: uuid.New(), Orgs: map[uuid.UUID][]string{org: personScopes}, Scopes: personScopes, ActiveOrgID: org},
		"session": {Source: session.SourceLocal, UserID: uuid.New(), Scopes: scope.Names(), ActiveOrgID: org},
		"key":     {Source: session.SourceAPIKey, KeyID: uuid.New(), Scopes: scope.Names(), ActiveOrgID: org},
		"support": {
			Source: session.SourceLocal, UserID: uuid.New(), Staff: true, ActiveOrgID: org,
			Support: &session.Support{OrgID: org, Mode: session.SupportRead, ExpiresAt: time.Now().Add(time.Hour)},
			Scopes:  authz.SupportScopes(session.SupportRead),
		},
	}
	const (
		ok  = apperror.Code("OK")
		gen = apperror.CodeForbidden
		sup = apperror.CodeSupportReadOnly
	)
	rows := []struct {
		proc                     string
		token, session, key, sup apperror.Code
	}{
		{invitev1connect.InviteServiceCreateInviteProcedure, gen, ok, gen, sup},
		{invitev1connect.InviteServiceResendInviteProcedure, gen, ok, gen, sup},
		{invitev1connect.InviteServiceConfirmDraftInviteProcedure, gen, ok, gen, sup},
		{agentv1connect.AgentServicePublishAgentProcedure, gen, ok, ok, sup},
		{authv1connect.AuthServiceUpdateProfileProcedure, gen, ok, gen, sup},
		{authv1connect.AuthServiceChangePasswordProcedure, gen, ok, gen, sup},
		{authv1connect.AuthServiceSignOutEverywhereProcedure, gen, ok, gen, sup},
		{authv1connect.AuthServiceSetActiveOrgProcedure, gen, ok, gen, sup},
		{authv1connect.AuthServiceCreateOwnOrgProcedure, gen, ok, gen, sup},
		{memberv1connect.MemberServiceLeaveOrgProcedure, gen, ok, gen, sup},
		{apikeyv1connect.APIKeyServiceCreateAPIKeyProcedure, gen, ok, ok, sup},
		{apikeyv1connect.APIKeyServiceRevokeAPIKeyProcedure, gen, ok, ok, sup},
		{authv1connect.AuthServiceListMyInvitesProcedure, gen, ok, gen, sup},
		{authv1connect.AuthServiceAcceptMyInviteProcedure, gen, ok, gen, sup},
		{authv1connect.AuthServiceWhoamiProcedure, ok, ok, ok, ok},
	}

	opts := authn.InterceptorOptions{Chain: authn.Chain{creds}, Permissions: permission.Table(), Required: true}
	stub := func(context.Context, *connect.Request[emptypb.Empty]) (*connect.Response[emptypb.Empty], error) {
		return connect.NewResponse(&emptypb.Empty{}), nil
	}
	mux := http.NewServeMux()
	for _, r := range rows {
		mux.Handle(r.proc, connect.NewUnaryHandler(r.proc, stub,
			connect.WithInterceptors(Wrap(nil), authn.Interceptor(opts), tenantFromPrincipal(permission.Table()))))
	}
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	for _, r := range rows {
		for name, want := range map[string]apperror.Code{"token": r.token, "session": r.session, "key": r.key, "support": r.sup} {
			t.Run(r.proc+"/"+name, func(t *testing.T) {
				client := connect.NewClient[emptypb.Empty, emptypb.Empty](http.DefaultClient, srv.URL+r.proc)
				req := connect.NewRequest(&emptypb.Empty{})
				req.Header().Set("Authorization", "Bearer "+name)
				_, err := client.CallUnary(t.Context(), req)
				if want == ok {
					require.NoError(t, err)
					return
				}
				require.Error(t, err)
				assert.Equal(t, want, matrixCode(err))
				if name == "token" {
					assert.Equal(t, authz.NoToken, matrixMeta(err)["permission"])
				}
			})
		}
	}
}
