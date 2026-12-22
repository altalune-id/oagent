package fakes

import (
	"context"
	"sync"

	"altalune.id/oagent/internal/channel"
	"altalune.id/oagent/internal/oauthgrant"
)

// CallLog records the order of calls across several fakes.
type CallLog struct {
	mu    sync.Mutex
	calls []string
}

// Add appends call; a nil log records nothing.
func (l *CallLog) Add(call string) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.calls = append(l.calls, call)
}

// Reset forgets the recorded calls.
func (l *CallLog) Reset() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.calls = nil
}

// Calls returns the recorded calls in order.
func (l *CallLog) Calls() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.calls...)
}

// ChannelGrants is a scripted channel.Grants that records what it was asked.
type ChannelGrants struct {
	Token                     string
	TokenErr, FindErr         error
	View                      *oauthgrant.View
	RevokeErr, DeleteErr      error
	OnRevoke                  func()
	Log                       *CallLog
	mu                        sync.Mutex
	Targets, Revoked, Deleted []oauthgrant.Target
	Resources                 []string
	Reasons                   []oauthgrant.Reason
	TokenCalls, FindCalls     int
}

var _ channel.Grants = (*ChannelGrants)(nil)

// AccessToken implements channel.Grants.
func (g *ChannelGrants) AccessToken(_ context.Context, t oauthgrant.Target, resource string) (string, error) {
	g.Log.Add("grants.AccessToken")
	g.mu.Lock()
	defer g.mu.Unlock()
	g.TokenCalls++
	g.Targets, g.Resources = append(g.Targets, t), append(g.Resources, resource)
	return g.Token, g.TokenErr
}

// Find implements channel.Grants.
func (g *ChannelGrants) Find(context.Context, oauthgrant.Target) (*oauthgrant.View, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.FindCalls++
	return g.View, g.FindErr
}

// Revoke implements channel.Grants.
func (g *ChannelGrants) Revoke(_ context.Context, t oauthgrant.Target, r oauthgrant.Reason) error {
	g.Log.Add("grants.Revoke")
	if g.OnRevoke != nil {
		g.OnRevoke()
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.Revoked, g.Reasons = append(g.Revoked, t), append(g.Reasons, r)
	return g.RevokeErr
}

// Delete implements channel.Grants.
func (g *ChannelGrants) Delete(_ context.Context, t oauthgrant.Target) error {
	g.Log.Add("grants.Delete")
	g.mu.Lock()
	defer g.mu.Unlock()
	g.Deleted = append(g.Deleted, t)
	return g.DeleteErr
}

// DeletedWebhook is one DeleteWebhook call.
type DeletedWebhook struct{ BaseURL, Project, EndpointID, Token string }

// ChannelRegistrar is a scripted channel.Registrar that records what it was asked.
type ChannelRegistrar struct {
	OrgList     []channel.ProviderOrg
	ProjectList []channel.ProviderProject
	DeviceList  []channel.ProviderDevice
	ListErr     error
	Endpoint    channel.Endpoint
	RegisterErr error
	DeleteErr   error
	Log         *CallLog

	mu          sync.Mutex
	Tokens      []string
	Registered  []channel.Connection
	RegisterURL []string
	Removed     []DeletedWebhook
}

var _ channel.Registrar = (*ChannelRegistrar)(nil)

// Orgs implements channel.Registrar.
func (r *ChannelRegistrar) Orgs(_ context.Context, _ channel.Connection, token string) ([]channel.ProviderOrg, error) {
	r.Log.Add("registrar.Orgs")
	r.mu.Lock()
	defer r.mu.Unlock()
	r.Tokens = append(r.Tokens, token)
	return r.OrgList, r.ListErr
}

// Projects implements channel.Registrar.
func (r *ChannelRegistrar) Projects(_ context.Context, _ channel.Connection, token, _ string) ([]channel.ProviderProject, error) {
	r.Log.Add("registrar.Projects")
	r.mu.Lock()
	defer r.mu.Unlock()
	r.Tokens = append(r.Tokens, token)
	return r.ProjectList, r.ListErr
}

// Devices implements channel.Registrar.
func (r *ChannelRegistrar) Devices(_ context.Context, _ channel.Connection, token, _ string) ([]channel.ProviderDevice, error) {
	r.Log.Add("registrar.Devices")
	r.mu.Lock()
	defer r.mu.Unlock()
	r.Tokens = append(r.Tokens, token)
	return r.DeviceList, r.ListErr
}

// RegisterWebhook implements channel.Registrar.
func (r *ChannelRegistrar) RegisterWebhook(_ context.Context, conn channel.Connection, token, url string) (channel.Endpoint, error) {
	r.Log.Add("registrar.RegisterWebhook")
	r.mu.Lock()
	defer r.mu.Unlock()
	r.Tokens = append(r.Tokens, token)
	r.Registered, r.RegisterURL = append(r.Registered, conn), append(r.RegisterURL, url)
	return r.Endpoint, r.RegisterErr
}

// DeleteWebhook implements channel.Registrar.
func (r *ChannelRegistrar) DeleteWebhook(_ context.Context, baseURL, project, endpointID, token string) error {
	r.Log.Add("registrar.DeleteWebhook")
	r.mu.Lock()
	defer r.mu.Unlock()
	r.Removed = append(r.Removed, DeletedWebhook{BaseURL: baseURL, Project: project, EndpointID: endpointID, Token: token})
	return r.DeleteErr
}
