package views

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/a-h/templ"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/internal/web/layout"
)

func render(t *testing.T, c templ.Component) string {
	t.Helper()
	var b bytes.Buffer
	require.NoError(t, c.Render(context.Background(), &b))
	return b.String()
}

func TestLogin_PasswordOnly(t *testing.T) {
	out := render(t, Login(layout.LayoutData{Title: "Sign in"}, LoginData{ForgotURL: "/forgot-password"}))
	assert.Contains(t, out, `name="password"`)
	assert.Contains(t, out, "Forgot password?")
	assert.Contains(t, out, "required autofocus>", "the email field takes focus when it is the only way in")
	assert.Contains(t, out, `<h1 class="text-2xl font-semibold text-balance">Sign in to OAgent</h1>`, "the page names the product, not just the tab")
	assert.Contains(t, out, "See what your agents did and why.", "the page says what OAgent is for")
	assert.Contains(t, out, "<title>Sign in · OAgent</title>")
	assert.Contains(t, out, `href="/terms"`, "OAgent's own password form links its terms")
	assert.NotContains(t, out, "card-body", "the sign-in page is one column, not a card")
}

func TestLogin_PasswordOff(t *testing.T) {
	out := render(t, Login(layout.LayoutData{Title: "Sign in"}, LoginData{PasswordOff: true, ForgotURL: "/forgot-password"}))
	for _, gone := range []string{`name="password"`, "Forgot password?", "<form"} {
		assert.NotContains(t, out, gone)
	}
}

func TestLogin_OIDCLeads(t *testing.T) {
	v := LoginData{OIDCURL: "/login/oidc?return_to=%2Fconsole%2F", ButtonLabel: "Continue with Acme ID", ForgotURL: "/forgot-password"}
	out := render(t, Login(layout.LayoutData{Title: "Sign in"}, v))
	button := strings.Index(out, ">Continue with Acme ID</a>")
	divider := strings.Index(out, "or sign in with a password")
	form := strings.Index(out, `name="password"`)
	require.True(t, button > 0 && divider > button && form > divider, "the button, then the divider, then the password form")
	assert.Contains(t, out, `<a class="btn btn-primary btn-block" href="/login/oidc?return_to=%2Fconsole%2F">`)
	assert.Contains(t, out, `<button class="btn mt-2 btn-outline" type="submit">Sign in</button>`, "one primary button per page")
	assert.NotContains(t, out, "New here?")
	assert.NotContains(t, out, "autofocus", "focus stays off the password form when the provider leads")

	v.PasswordOff, v.NewHere = true, true
	out = render(t, Login(layout.LayoutData{Title: "Sign in"}, v))
	assert.Contains(t, out, "Continue with Acme ID")
	assert.Contains(t, out, "New here? Signing in creates your account.")
	for _, gone := range []string{`name="password"`, "or sign in with a password", "Forgot password?", "<form", "OAgent uses your account"} {
		assert.NotContains(t, out, gone)
	}
	assert.Contains(t, out, `<a class="link" href="/terms">Terms</a> · <a class="link" href="/privacy">Privacy</a>`, "the legal links show in every sign-in mode")
}

func TestLogin_NamesTheIssuerAndThePage(t *testing.T) {
	v := LoginData{
		OIDCURL: "/login/oidc", ButtonLabel: "Continue with your Altalune account", PasswordOff: true, NewHere: true,
		IssuerHost: "othra.example", PageURL: "oagent.example/login",
	}
	out := render(t, Login(layout.LayoutData{Title: "Sign in"}, v))
	assert.Contains(t, out, "OAgent uses your account on othra.example.", "the help line names the issuer host, never an upstream provider")
	assert.Contains(t, out, `<p class="font-mono text-xs text-base-content/70">oagent.example/login</p>`)
	assert.Contains(t, out, `<img src="/static/oagent-mark.svg" alt="" width="20" height="20" class="size-5 shrink-0">`, "the brand mark is decorative; the name beside it is the text")
	assert.Equal(t, 1, strings.Count(out, "btn-primary"), "one primary button")
	help := strings.Index(out, "OAgent uses your account")
	page := strings.Index(out, "oagent.example/login")
	require.True(t, strings.Index(out, ">Continue with your Altalune account</a>") < help && help < page, "the button, then the help line, then the page address")

	v.PageURL, v.IssuerHost, v.NewHere = "", "", false
	out = render(t, Login(layout.LayoutData{Title: "Sign in"}, v))
	assert.NotContains(t, out, "font-mono", "no address line without a public URL")
	assert.NotContains(t, out, "text-ui text-base-content/70", "no empty help line")
}

func TestLogin_ContinueAs(t *testing.T) {
	v := LoginData{
		OIDCURL: "/login/oidc?login_hint=ada%40example.com", ButtonLabel: "Continue with Acme ID",
		LastUser: "ada@example.com", SwitchURL: "/login/oidc?prompt=select_account",
	}
	out := render(t, Login(layout.LayoutData{Title: "Sign in"}, v))
	assert.Contains(t, out, `<a class="btn btn-primary btn-block" href="/login/oidc?login_hint=ada%40example.com">`)
	assert.Contains(t, out, `Continue as <span class="truncate">ada@example.com</span>`)
	assert.Contains(t, out, `<a class="link" href="/login/oidc?prompt=select_account">Use another account</a>`)
	assert.NotContains(t, out, "Continue with Acme ID", "the remembered account leads")
	assert.Contains(t, out, `name="password"`, "the password form stays")

	v.LastUser = "<b>x</b>@example.com"
	assert.Contains(t, render(t, Login(layout.LayoutData{Title: "Sign in"}, v)), "&lt;b&gt;x&lt;/b&gt;@example.com", "the email is escaped")
}

func TestSignInError_SuspendedBackIsAGhostButtonOnTheLeft(t *testing.T) {
	out := render(t, SignInError(layout.LayoutData{Title: "Sign in"}, SignInErrorData{
		Code: "AUT008", Message: "This account is suspended. Contact help@example.com.", BackURL: "/login",
	}))
	assert.Contains(t, out, "This account is suspended. Contact help@example.com.")
	assert.Contains(t, out, `<a class="btn btn-ghost self-start" href="/login">Back to sign in</a>`)
}

func TestSignInError(t *testing.T) {
	d := layout.LayoutData{Title: "Sign in"}
	for name, tc := range map[string]struct {
		v       SignInErrorData
		title   string
		body    string
		another bool
	}{
		"not invited": {SignInErrorData{Code: "AUT005", Reason: "not_invited", Email: "ana@acme.test"}, "You need an invite", "has no account here", true},
		"removed":     {SignInErrorData{Code: "AUT005", Reason: "removed", Email: "ana@acme.test"}, "You can&#39;t sign in here", "Ask an admin to check your account.", false},
		"unverified":  {SignInErrorData{Code: "AUT005", Reason: "email_unverified", Email: "ana@acme.test"}, "Verify your email", "isn&#39;t verified at your sign-in provider yet", true},
		"expired":     {SignInErrorData{Code: "AUT006"}, "This sign-in expired", "Make sure this site may use cookies.", false},
		"conflict":    {SignInErrorData{Code: "AUT007", Email: "ana@acme.test"}, "This account uses another sign-in", "is linked to a different identity", true},
	} {
		tc.v.AnotherURL, tc.v.BackURL = "/login/oidc?prompt=select_account", "/login"
		out := render(t, SignInError(d, tc.v))
		assert.Contains(t, out, tc.title, name)
		assert.Contains(t, out, tc.body, name)
		assert.Contains(t, out, `role="alert"`, name)
		assert.Contains(t, out, `href="/login">Back to sign in</a>`, name)
		assert.Equal(t, tc.another, strings.Contains(out, "Sign in with another account"), name)
		assert.Contains(t, out, "Error code: "+tc.v.Code, "%s: the labelled code, for support", name)
		if tc.v.Email != "" && tc.v.Reason != "removed" {
			assert.Contains(t, out, "ana@acme.test", name)
		}
	}
	out := render(t, SignInError(d, SignInErrorData{Code: "AUT005", Email: `<script>x</script>`, BackURL: "/login"}))
	assert.NotContains(t, out, "<script>x", "the email is escaped")
	assert.NotContains(t, out, "Sign in with another account", "no picker link without its URL")

	out = render(t, SignInError(d, SignInErrorData{Code: "AUT007", Email: "ana@acme.test", BackURL: "/login"}))
	assert.Contains(t, out, "or with your password")
	out = render(t, SignInError(d, SignInErrorData{Code: "AUT007", Email: "ana@acme.test", BackURL: "/login", PasswordOff: true}))
	assert.Contains(t, out, "Sign in with that one.")
	assert.NotContains(t, out, "password", "no password to offer when passwords are off")
}
