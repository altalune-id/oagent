package widget_test

import (
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/apperror"
	"altalune.id/oagent/internal/widget"
)

const origin = "https://shop.example.com"

func openWidget(t *testing.T, f *fixture, edit func(*widget.Settings)) *widget.Widget {
	t.Helper()
	s := anonymous(true)
	s.AllowSigned = true
	s.AllowedOrigins = []string{origin}
	if edit != nil {
		edit(&s)
	}
	w, err := f.svc.Create(f.ctx, f.agent, s)
	require.NoError(t, err)
	return w
}

func start(f *fixture, w *widget.Widget, req widget.SessionRequest) (widget.Grant, error) {
	if req.Origin == "" {
		req.Origin = origin
	}
	return f.svc.StartSession(f.ctx, w.PublicID, req)
}

func admit(f *fixture, key, token string) (widget.Admission, error) {
	claims, err := f.svc.Verify(f.ctx, key, token)
	if err != nil {
		return widget.Admission{}, err
	}
	return f.svc.Admit(f.ctx, claims)
}

func TestStartSession_MintsAnAnonymousVisitor(t *testing.T) {
	f := newFixture(true)
	w := openWidget(t, f, nil)

	g, err := start(f, w, widget.SessionRequest{Actor: "cart-9"})
	require.NoError(t, err)
	assert.Equal(t, int32(900), g.ExpiresIn)
	assert.True(t, strings.HasPrefix(g.Token, "wst_"))
	assert.True(t, strings.HasPrefix(g.Visitor, "wvs_"))

	a, err := admit(f, w.PublicID, g.Token)
	require.NoError(t, err)
	assert.Equal(t, widget.VisitorAnonymous, a.Kind)
	assert.Regexp(t, `^[0-9a-f]{64}:cart-9$`, a.Value)
	assert.NotContains(t, a.Value, g.Visitor)

	again, err := start(f, w, widget.SessionRequest{Visitor: g.Visitor, Actor: "cart-9"})
	require.NoError(t, err)
	assert.Equal(t, g.Visitor, again.Visitor)
	b, err := admit(f, w.PublicID, again.Token)
	require.NoError(t, err)
	assert.Equal(t, a.Value, b.Value, "one secret is one visitor")

	other, err := start(f, w, widget.SessionRequest{Actor: "cart-9"})
	require.NoError(t, err)
	c, err := admit(f, w.PublicID, other.Token)
	require.NoError(t, err)
	assert.NotEqual(t, a.Value, c.Value, "another secret is another visitor")
}

func TestSessions_NameTheVisitorByAnOpaqueIdentity(t *testing.T) {
	f := newFixture(true)
	w := openWidget(t, f, nil)
	ref, err := f.svc.Resolve(f.ctx, w.PublicID)
	require.NoError(t, err)

	g, err := start(f, w, widget.SessionRequest{Actor: "cart-9"})
	require.NoError(t, err)
	require.NotEmpty(t, g.Identity)
	a, err := admit(f, w.PublicID, g.Token)
	require.NoError(t, err)
	assert.Equal(t, g.Identity, a.Identity)
	assert.Equal(t, a.Widget.TokenEpoch, g.Epoch)
	for _, raw := range []string{g.Visitor, "cart-9"} {
		assert.NotContains(t, g.Identity, raw)
	}

	_, err = f.svc.EndSessions(f.ctx, w.ID)
	require.NoError(t, err)
	again, err := start(f, w, widget.SessionRequest{Visitor: g.Visitor, Actor: "cart-9"})
	require.NoError(t, err)
	assert.Equal(t, g.Identity, again.Identity, "an epoch bump keeps the visitor's name")
	assert.Equal(t, g.Epoch+1, again.Epoch)

	other, err := start(f, w, widget.SessionRequest{Actor: "cart-9"})
	require.NoError(t, err)
	assert.NotEqual(t, g.Identity, other.Identity)

	anonymous, err := start(f, w, widget.SessionRequest{Visitor: g.Visitor})
	require.NoError(t, err)
	signed, err := f.svc.IssueSigned(f.ctx, ref, g.Visitor)
	require.NoError(t, err)
	assert.NotEqual(t, anonymous.Identity, signed.Identity, "a signed value is never an anonymous one")
	renewed, err := f.svc.IssueSigned(f.ctx, ref, g.Visitor)
	require.NoError(t, err)
	assert.Equal(t, signed.Identity, renewed.Identity)

	preview, err := f.svc.IssuePreview(f.ctx, w.ID, "MEMBERpub")
	require.NoError(t, err)
	assert.NotEmpty(t, preview.Identity)
	assert.NotContains(t, preview.Identity, "MEMBERpub")
}

func TestStartSession_EveryWidgetRefusalLooksAlike(t *testing.T) {
	cases := map[string]struct {
		secret bool
		edit   func(*widget.Settings)
		req    widget.SessionRequest
		key    string
	}{
		"unknown widget":            {secret: true, key: "abcdefghijklmnopqrstu"},
		"malformed key":             {secret: true, key: "nope"},
		"switched off":              {secret: true, edit: func(s *widget.Settings) { s.Enabled = false }},
		"anonymous off":             {secret: true, edit: func(s *widget.Settings) { s.AllowAnonymous = false }},
		"unlisted origin":           {secret: true, req: widget.SessionRequest{Origin: "https://evil.example"}},
		"suffix of an origin":       {secret: true, req: widget.SessionRequest{Origin: origin + ".evil.example"}},
		"null origin":               {secret: true, req: widget.SessionRequest{Origin: "null"}},
		"no origin":                 {secret: true, req: widget.SessionRequest{Origin: "-"}},
		"empty list":                {secret: true, edit: func(s *widget.Settings) { s.AllowedOrigins = nil }},
		"no signing secret":         {secret: false},
		"null origin with a ticket": {secret: true, req: widget.SessionRequest{Origin: "null", Ticket: "ticket"}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			f := newFixture(true)
			w := openWidget(t, f, tc.edit)
			if !tc.secret {
				f.svc.WithSigningSecret("")
			}
			req := tc.req
			switch req.Origin {
			case "":
				req.Origin = origin
			case "-":
				req.Origin = ""
			}
			if req.Ticket == "ticket" {
				req.Ticket = f.ticket(t, w)
			}
			key := tc.key
			if key == "" {
				key = w.PublicID
			}

			_, err := f.svc.StartSession(f.ctx, key, req)

			assert.True(t, widget.IsNotFoundError(err), "got %v", err)
		})
	}
}

func (f *fixture) ticket(t *testing.T, w *widget.Widget) string {
	t.Helper()
	ticket, err := f.svc.EmbedTicket(f.ctx, w)
	require.NoError(t, err)
	return ticket
}

func TestStartSession_TakesATicketInPlaceOfAListedOrigin(t *testing.T) {
	f := newFixture(true)
	w := openWidget(t, f, func(s *widget.Settings) { s.AllowedOrigins = nil })
	other := newFixture(true)
	otherWidget := openWidget(t, other, nil)

	_, err := start(f, w, widget.SessionRequest{Origin: "https://embed.example", Ticket: f.ticket(t, w)})
	require.NoError(t, err)

	_, err = start(f, w, widget.SessionRequest{Ticket: other.ticket(t, otherWidget)})
	assert.True(t, widget.IsTokenError(err), "another widget's ticket: %v", err)

	old := f.ticket(t, w)
	_, err = f.svc.EndSessions(f.ctx, w.ID)
	require.NoError(t, err)
	_, err = start(f, w, widget.SessionRequest{Ticket: old})
	assert.True(t, widget.IsTokenError(err), "a ticket from before the epoch bump: %v", err)
}

func TestStartSession_ALiveTicketHoldsNoSwitchOpen(t *testing.T) {
	for name, off := range map[string]func(*widget.Settings){
		"switched off":  func(s *widget.Settings) { s.Enabled = false },
		"anonymous off": func(s *widget.Settings) { s.AllowAnonymous = false; s.AllowSigned = true },
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(true)
			w := openWidget(t, f, nil)
			ticket := f.ticket(t, w)
			s := w.Settings
			off(&s)
			_, err := f.svc.Update(f.ctx, w.ID, s)
			require.NoError(t, err)
			_, err = start(f, w, widget.SessionRequest{Origin: "https://embed.example", Ticket: ticket})
			assert.True(t, widget.IsNotFoundError(err), "%v", err)
		})
	}
}

func TestStartSession_RefusesBadInput(t *testing.T) {
	f := newFixture(true)
	w := openWidget(t, f, nil)
	for _, actor := range []string{"person:abc", "KEY:abc", "Person:abc", "a b", strings.Repeat("a", 129), "a\n"} {
		_, err := start(f, w, widget.SessionRequest{Actor: actor})
		ae, ok := apperror.AsAppError(err)
		require.True(t, ok, "actor %q: %v", actor, err)
		assert.Equal(t, apperror.CodeValidation, ae.Code(), "actor %q", actor)
	}
	for _, secret := range []string{"wvs_short", "x", "wst_" + strings.Repeat("a", 43)} {
		_, err := start(f, w, widget.SessionRequest{Visitor: secret})
		assert.True(t, widget.IsTokenError(err), "secret %q: %v", secret, err)
	}
}

func TestAdmit_ChecksTheWidgetOnEveryCall(t *testing.T) {
	cases := map[string]func(t *testing.T, f *fixture, w *widget.Widget){
		"switched off": func(t *testing.T, f *fixture, w *widget.Widget) {
			s := w.Settings
			s.Enabled = false
			_, err := f.svc.Update(f.ctx, w.ID, s)
			require.NoError(t, err)
		},
		"anonymous off": func(t *testing.T, f *fixture, w *widget.Widget) {
			s := w.Settings
			s.AllowAnonymous = false
			_, err := f.svc.Update(f.ctx, w.ID, s)
			require.NoError(t, err)
		},
		"sessions ended": func(t *testing.T, f *fixture, w *widget.Widget) {
			_, err := f.svc.EndSessions(f.ctx, w.ID)
			require.NoError(t, err)
		},
		"deleted": func(t *testing.T, f *fixture, w *widget.Widget) {
			require.NoError(t, f.svc.Delete(f.ctx, w.ID))
		},
		"secret removed": func(_ *testing.T, f *fixture, _ *widget.Widget) { f.svc.WithSigningSecret("") },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			f := newFixture(true)
			w := openWidget(t, f, nil)
			g, err := start(f, w, widget.SessionRequest{})
			require.NoError(t, err)
			_, err = admit(f, w.PublicID, g.Token)
			require.NoError(t, err)

			change(t, f, w)

			_, err = admit(f, w.PublicID, g.Token)
			assert.True(t, widget.IsTokenError(err), "got %v", err)
		})
	}
}

func TestVerify_BindsTheTokenToItsWidget(t *testing.T) {
	f := newFixture(true)
	w := openWidget(t, f, nil)
	g, err := start(f, w, widget.SessionRequest{})
	require.NoError(t, err)

	_, err = f.svc.Verify(f.ctx, "abcdefghijklmnopqrstu", g.Token)

	assert.True(t, widget.IsTokenError(err), "got %v", err)
}

func TestIssueSigned_NeedsAWidgetOpenToSignedUsers(t *testing.T) {
	f := newFixture(true)
	w := openWidget(t, f, nil)
	ref, err := f.svc.Resolve(f.ctx, w.PublicID)
	require.NoError(t, err)

	g, err := f.svc.IssueSigned(f.ctx, ref, "customer-7")
	require.NoError(t, err)
	assert.Empty(t, g.Visitor)
	a, err := admit(f, w.PublicID, g.Token)
	require.NoError(t, err)
	assert.Equal(t, widget.VisitorSigned, a.Kind)
	assert.Equal(t, "customer-7", a.Value)

	for _, user := range []string{"", "person:abc", "key:abc", "a b"} {
		_, err := f.svc.IssueSigned(f.ctx, ref, user)
		ae, ok := apperror.AsAppError(err)
		require.True(t, ok, "user %q: %v", user, err)
		assert.Equal(t, apperror.CodeValidation, ae.Code())
	}

	s := w.Settings
	s.AllowSigned = false
	_, err = f.svc.Update(f.ctx, w.ID, s)
	require.NoError(t, err)
	_, err = f.svc.IssueSigned(f.ctx, ref, "customer-7")
	assert.True(t, widget.IsNotFoundError(err), "signed off: %v", err)
	_, err = admit(f, w.PublicID, g.Token)
	assert.True(t, widget.IsTokenError(err), "a live signed token ends too: %v", err)
}

func TestIssuePreview_WorksWhileTheWidgetIsOff(t *testing.T) {
	f := newFixture(true)
	w := openWidget(t, f, func(s *widget.Settings) { s.Enabled, s.AllowAnonymous, s.AllowSigned = false, false, false })

	g, err := f.svc.IssuePreview(f.ctx, w.ID, "memberPublicId0000001")
	require.NoError(t, err)

	a, err := admit(f, w.PublicID, g.Token)
	require.NoError(t, err)
	assert.Equal(t, widget.VisitorPreview, a.Kind)
	assert.Equal(t, "person:memberPublicId0000001", a.Value)
}

func TestConfig_SaysOnlyThatASwitchedOffWidgetIsOff(t *testing.T) {
	f := newFixture(true)
	w := openWidget(t, f, func(s *widget.Settings) { s.Enabled = false })

	got, err := f.svc.Config(f.ctx, w.PublicID)
	require.NoError(t, err)
	assert.Equal(t, widget.PublicConfig{}, got)

	_, err = f.svc.Config(f.ctx, "abcdefghijklmnopqrstu")
	assert.True(t, widget.IsNotFoundError(err))
}

func TestLogout_NamesTheVisitorAndRevokesIt(t *testing.T) {
	f := newFixture(true)
	w := openWidget(t, f, nil)
	g, err := start(f, w, widget.SessionRequest{})
	require.NoError(t, err)

	fromSecret, err := f.svc.Departing(f.ctx, w.PublicID, "", g.Visitor)
	require.NoError(t, err)
	assert.False(t, fromSecret.Proven, "a secret alone proves no visitor ever existed")
	assert.True(t, fromSecret.Prefix)
	assert.Len(t, fromSecret.Value, 64)

	fromBoth, err := f.svc.Departing(f.ctx, w.PublicID, g.Token, g.Visitor)
	require.NoError(t, err)
	assert.True(t, fromBoth.Proven)
	assert.Equal(t, fromSecret.Value, fromBoth.Value)

	stale, err := f.svc.Departing(f.ctx, w.PublicID, "wst_stale.token", g.Visitor)
	require.NoError(t, err, "a dead token does not stop a logout by secret")
	require.NotNil(t, stale)

	_, err = f.svc.Departing(f.ctx, w.PublicID, "wst_stale.token", "")
	assert.True(t, widget.IsTokenError(err), "no credential: %v", err)

	require.NoError(t, f.svc.Revoke(f.ctx, *fromBoth))
	_, err = admit(f, w.PublicID, g.Token)
	assert.True(t, widget.IsTokenError(err), "a live token of a revoked visitor: %v", err)
	_, err = start(f, w, widget.SessionRequest{Visitor: g.Visitor})
	assert.True(t, widget.IsTokenError(err), "the revoked secret: %v", err)
	assert.NotEqual(t, uuid.Nil, fromBoth.Widget.ID)
}
