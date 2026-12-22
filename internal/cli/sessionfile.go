package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const sessionFileVersion = 2

type sessionFile struct {
	Version  int                `json:"version"`
	Profiles map[string]profile `json:"profiles"`
}

type profile struct {
	URL       string        `json:"url"`
	Session   string        `json:"session,omitempty"` // SECURITY: the signed oagent_sid value; never printed
	ExpiresAt time.Time     `json:"expiresAt"`
	Principal principalView `json:"principal"`
	Token     *profileToken `json:"token,omitempty"`
}

type profileToken struct {
	Issuer   string   `json:"issuer"`
	ClientID string   `json:"clientId"`
	Resource string   `json:"resource"`
	Access   string   `json:"access"`            // SECURITY: never printed
	Refresh  string   `json:"refresh,omitempty"` // SECURITY: never printed
	Scopes   []string `json:"scopes,omitempty"`
}

// NOTE: principalView mirrors the JSON /login returns and whoami refreshes.
type principalView struct {
	Source        string   `json:"source"`
	UserID        string   `json:"userId,omitempty"`
	Email         string   `json:"email,omitempty"`
	Name          string   `json:"name,omitempty"`
	ActiveOrgID   string   `json:"activeOrgId,omitempty"`
	ActiveOrgSlug string   `json:"activeOrgSlug,omitempty"`
	Permissions   []string `json:"permissions"`
	Operator      bool     `json:"operator"`
}

func loadSessionFile(path string) (*sessionFile, error) {
	info, err := os.Stat(path) //nolint:gosec // operator-chosen path (cli.sessionFile).
	if errors.Is(err, fs.ErrNotExist) {
		return &sessionFile{Version: sessionFileVersion, Profiles: map[string]profile{}}, nil
	}
	if err != nil {
		return nil, &SessionFileError{Path: path, Err: err}
	}
	if info.Mode().Perm()&0o077 != 0 {
		mode := info.Mode().Perm()
		return nil, &SessionFileError{Path: path, Err: fmt.Errorf("mode %o lets others read its tokens; run chmod 600 %s", mode, path)}
	}
	b, err := os.ReadFile(path) //nolint:gosec // operator-chosen path (cli.sessionFile).
	if err != nil {
		return nil, &SessionFileError{Path: path, Err: err}
	}
	var f sessionFile
	if err := json.Unmarshal(b, &f); err != nil {
		return nil, &SessionFileError{Path: path, Err: err}
	}
	if f.Version > sessionFileVersion {
		err := fmt.Errorf("format version %d is newer than this binary reads (%d); upgrade oagent", f.Version, sessionFileVersion)
		return nil, &SessionFileError{Path: path, Err: err}
	}
	if f.Profiles == nil {
		f.Profiles = map[string]profile{}
	}
	return &f, nil
}

// NOTE: written to a fresh 0600 temp file then renamed, so a crash never leaves a half-written file.
func saveSessionFile(path string, f *sessionFile) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return &SessionFileError{Path: path, Err: err}
	}
	f.Version = sessionFileVersion
	b, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return &SessionFileError{Path: path, Err: err}
	}
	tmp, err := os.CreateTemp(dir, filepath.Base(path)+".*.tmp")
	if err != nil {
		return &SessionFileError{Path: path, Err: err}
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if _, err := tmp.Write(b); err != nil {
		_ = tmp.Close()
		return &SessionFileError{Path: path, Err: err}
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return &SessionFileError{Path: path, Err: err}
	}
	if err := tmp.Close(); err != nil {
		return &SessionFileError{Path: path, Err: err}
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return &SessionFileError{Path: path, Err: err}
	}
	return nil
}

type profileStore struct{ path string }

func (s profileStore) load(name string) (*profile, error) {
	f, err := loadSessionFile(s.path)
	if err != nil {
		return nil, err
	}
	p, ok := f.Profiles[name]
	if !ok {
		return nil, nil
	}
	return &p, nil
}

// SECURITY: every write holds the session file lock, so concurrent processes never lose a rotated refresh token.
func (s profileStore) edit(ctx context.Context, fn func(profiles map[string]profile) (changed bool, err error)) error {
	unlock, err := lockSessionFile(ctx, s.path)
	if err != nil {
		return &SessionFileError{Path: s.path, Err: err}
	}
	defer unlock()
	f, err := loadSessionFile(s.path)
	if err != nil {
		return err
	}
	changed, fnErr := fn(f.Profiles)
	if !changed {
		return fnErr
	}
	if err := saveSessionFile(s.path, f); err != nil {
		return errors.Join(fnErr, err)
	}
	return fnErr
}

func expandHome(path string) string {
	rest, ok := strings.CutPrefix(path, "~/")
	if !ok {
		return path
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return path
	}
	return filepath.Join(home, rest)
}
