package cli

import (
	"errors"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"altalune.id/oagent/internal/apiclient"
	"altalune.id/oagent/internal/auth"
)

const defaultProfile = "default"

// NOTE: precedence is --profile > OAGENT_PROFILE > "default".
func profileName(cmd *cobra.Command) string {
	if f := cmd.Root().PersistentFlags().Lookup("profile"); f != nil && f.Changed {
		if v := strings.TrimSpace(f.Value.String()); v != "" {
			return v
		}
	}
	if v := strings.TrimSpace(os.Getenv("OAGENT_PROFILE")); v != "" {
		return v
	}
	return defaultProfile
}

// SECURITY: precedence is --token > --token-file > OAGENT_TOKEN > the profile's token or session, sent only to its own URL while valid.
func resolveCredential(cmd *cobra.Command, url string, p *profile, now time.Time, tokens tokenSource) (apiclient.Credential, error) {
	token, err := resolveToken(cmd)
	if err != nil {
		return apiclient.Credential{}, err
	}
	if token != "" {
		return apiclient.Credential{Token: token}, nil
	}
	if p == nil || p.URL == "" {
		return apiclient.Credential{}, nil
	}
	name := profileName(cmd)
	if !sameURL(p.URL, url) {
		return apiclient.Credential{}, &ProfileHostMismatchError{Profile: name, ProfileURL: p.URL, URL: url}
	}
	switch {
	case p.Token != nil:
		access, err := tokens.accessToken(cmd.Context(), url)
		if err != nil {
			return apiclient.Credential{}, err
		}
		return apiclient.Credential{Token: access}, nil
	case p.Session != "":
		if !now.Before(p.ExpiresAt) {
			return apiclient.Credential{}, &SessionExpiredError{Profile: name}
		}
		return apiclient.Credential{Session: p.Session}, nil
	}
	return apiclient.Credential{}, &SessionExpiredError{Profile: name}
}

func sameURL(a, b string) bool {
	return strings.TrimRight(a, "/") == strings.TrimRight(b, "/")
}

type remote struct {
	path        string
	file        *sessionFile
	name        string
	profile     *profile
	url         string
	cred        apiclient.Credential
	fromProfile bool
}

func resolveRemote(cmd *cobra.Command) (remote, error) {
	r, err := loadProfile(cmd)
	if err != nil {
		return remote{}, err
	}
	r.url = resolveURL(cmd, r.profile)
	tokens := tokenSource{store: profileStore{path: r.path}, name: r.name, httpClient: auth.OAuthHTTPClient(), now: time.Now}
	r.cred, err = resolveCredential(cmd, r.url, r.profile, time.Now(), tokens)
	if err != nil {
		return r, err
	}
	explicit, err := resolveToken(cmd)
	r.fromProfile = err == nil && explicit == "" && (r.cred.Token != "" || r.cred.Session != "")
	return r, err
}

func sessionStore(cmd *cobra.Command) (store profileStore, name string, err error) {
	cfg := configFromCtx(cmd.Context())
	if cfg == nil || cfg.CLI.SessionFile == "" {
		return profileStore{}, "", errors.New("cli: cli.sessionFile is not set")
	}
	return profileStore{path: expandHome(cfg.CLI.SessionFile)}, profileName(cmd), nil
}

func loadProfile(cmd *cobra.Command) (remote, error) {
	store, name, err := sessionStore(cmd)
	if err != nil {
		return remote{}, err
	}
	r := remote{path: store.path, name: name}
	f, err := loadSessionFile(r.path)
	if err != nil {
		return remote{}, err
	}
	r.file = f
	if p, ok := f.Profiles[r.name]; ok {
		r.profile = &p
	}
	return r, nil
}

type sessionProfiles struct{ httpClient *http.Client }

var _ auth.CLIProfiles = sessionProfiles{}

func (s sessionProfiles) oauthClient() *http.Client {
	if s.httpClient != nil {
		return s.httpClient
	}
	return auth.OAuthHTTPClient()
}

func (sessionProfiles) Target(cmd *cobra.Command) (name, url string, err error) {
	r, err := loadProfile(cmd)
	if err != nil {
		return "", "", err
	}
	return r.name, resolveURL(cmd, r.profile), nil
}

func (sessionProfiles) Current(cmd *cobra.Command) (string, *auth.CLISession, error) {
	r, err := loadProfile(cmd)
	if err != nil || r.profile == nil {
		return r.name, nil, err
	}
	s := r.profile.session()
	return r.name, &s, nil
}

func (s sessionProfiles) Save(cmd *cobra.Command, sess auth.CLISession) error {
	store, name, err := sessionStore(cmd)
	if err != nil {
		return err
	}
	return store.edit(cmd.Context(), func(profiles map[string]profile) (bool, error) {
		old, ok := profiles[name]
		replaced := sess.Token == nil || (old.Token != nil && sess.Token.Refresh != old.Token.Refresh)
		if ok && old.Token != nil && old.Token.Refresh != "" && replaced {
			revokeRefresh(cmd.Context(), s.oauthClient(), *old.Token, cmd.ErrOrStderr())
		}
		profiles[name] = profileOf(sess)
		return true, nil
	})
}

func (sessionProfiles) SetPrincipal(cmd *cobra.Command, url string, p auth.CLIPrincipal) error {
	store, name, err := sessionStore(cmd)
	if err != nil {
		return err
	}
	return store.edit(cmd.Context(), func(profiles map[string]profile) (bool, error) {
		cur, ok := profiles[name]
		if !ok || !sameURL(cur.URL, url) {
			return false, nil
		}
		cur.Principal = profileOf(auth.CLISession{Principal: p}).Principal
		profiles[name] = cur
		return true, nil
	})
}

func (s sessionProfiles) Remove(cmd *cobra.Command) error {
	store, name, err := sessionStore(cmd)
	if err != nil {
		return err
	}
	return store.edit(cmd.Context(), func(profiles map[string]profile) (bool, error) {
		if old, ok := profiles[name]; ok && old.Token != nil && old.Token.Refresh != "" {
			revokeRefresh(cmd.Context(), s.oauthClient(), *old.Token, cmd.ErrOrStderr())
		}
		delete(profiles, name)
		return true, nil
	})
}

func (p profile) session() auth.CLISession {
	v := p.Principal
	var token *auth.CLIToken
	if p.Token != nil {
		t := auth.CLIToken(*p.Token)
		token = &t
	}
	return auth.CLISession{
		URL: p.URL, Session: p.Session, ExpiresAt: p.ExpiresAt, Token: token,
		Principal: auth.CLIPrincipal{
			Source: v.Source, UserID: v.UserID, Email: v.Email, Name: v.Name,
			ActiveOrgID: v.ActiveOrgID, ActiveOrgSlug: v.ActiveOrgSlug, Permissions: v.Permissions, Operator: v.Operator,
		},
	}
}

func profileOf(s auth.CLISession) profile {
	v := s.Principal
	var token *profileToken
	if s.Token != nil {
		t := profileToken(*s.Token)
		token = &t
	}
	return profile{
		URL: s.URL, Session: s.Session, ExpiresAt: s.ExpiresAt, Token: token,
		Principal: principalView{
			Source: v.Source, UserID: v.UserID, Email: v.Email, Name: v.Name,
			ActiveOrgID: v.ActiveOrgID, ActiveOrgSlug: v.ActiveOrgSlug, Permissions: v.Permissions, Operator: v.Operator,
		},
	}
}
