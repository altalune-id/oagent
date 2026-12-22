package cli

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSessionFile_SaveIsPrivate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "session.json")
	f := &sessionFile{Profiles: map[string]profile{"dev": {URL: "http://a", Session: "s", ExpiresAt: time.Now().UTC()}}}
	require.NoError(t, saveSessionFile(path, f))

	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	dir, err := os.Stat(filepath.Dir(path))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o700), dir.Mode().Perm())
	_, err = os.Stat(path + ".tmp")
	assert.True(t, os.IsNotExist(err), "the temp file is renamed away")
}

func TestSessionFile_RoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "session.json")
	in := &sessionFile{Profiles: map[string]profile{"dev": {
		URL: "http://a", Session: "s", ExpiresAt: time.Now().UTC().Truncate(time.Second),
		Principal: principalView{Source: "local", Email: "ada@example.com", ActiveOrgSlug: "acme", Permissions: []string{"*"}},
	}}}
	require.NoError(t, saveSessionFile(path, in))

	out, err := loadSessionFile(path)
	require.NoError(t, err)
	assert.Equal(t, sessionFileVersion, out.Version)
	assert.Equal(t, in.Profiles, out.Profiles)
}

func TestSessionFile_MissingIsEmpty(t *testing.T) {
	f, err := loadSessionFile(filepath.Join(t.TempDir(), "nope.json"))
	require.NoError(t, err)
	assert.Empty(t, f.Profiles)
}

func TestSessionFile_CorruptNamesThePath(t *testing.T) {
	path := filepath.Join(t.TempDir(), "session.json")
	require.NoError(t, os.WriteFile(path, []byte("not json"), 0o600))

	_, err := loadSessionFile(path)
	require.True(t, IsSessionFileError(err), "%v", err)
	assert.Contains(t, err.Error(), path)
}

func TestExpandHome(t *testing.T) {
	home, err := os.UserHomeDir()
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(home, ".oagent", "session.json"), expandHome("~/.oagent/session.json"))
	assert.Equal(t, "/abs/session.json", expandHome("/abs/session.json"))
}

func TestSessionFile_LoadsVersion1AndWritesVersion2(t *testing.T) {
	path := filepath.Join(t.TempDir(), "session.json")
	v1 := `{"version": 1, "profiles": {"dev": {"url": "http://a", "session": "sid", "expiresAt": "2030-01-01T00:00:00Z", "principal": {"source": "local"}}}}`
	require.NoError(t, os.WriteFile(path, []byte(v1), 0o600))

	p, err := profileStore{path: path}.load("dev")
	require.NoError(t, err)
	require.NotNil(t, p)
	assert.Equal(t, "sid", p.Session)

	require.NoError(t, profileStore{path: path}.edit(t.Context(), func(map[string]profile) (bool, error) { return true, nil }))
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	var got struct {
		Version  int                `json:"version"`
		Profiles map[string]profile `json:"profiles"`
	}
	require.NoError(t, json.Unmarshal(raw, &got))
	assert.Equal(t, 2, got.Version)
	assert.Equal(t, "sid", got.Profiles["dev"].Session)
}

func TestSessionFile_RefusesANewerFormatAndALooseMode(t *testing.T) {
	dir := t.TempDir()
	newer := filepath.Join(dir, "newer.json")
	require.NoError(t, os.WriteFile(newer, []byte(`{"version": 3, "profiles": {}}`), 0o600))
	_, err := loadSessionFile(newer)
	require.True(t, IsSessionFileError(err), "%v", err)
	assert.Contains(t, err.Error(), "upgrade oagent")

	loose := filepath.Join(dir, "loose.json")
	require.NoError(t, os.WriteFile(loose, []byte(`{"version": 2, "profiles": {}}`), 0o600))
	require.NoError(t, os.Chmod(loose, 0o644))
	_, err = loadSessionFile(loose)
	require.True(t, IsSessionFileError(err), "%v", err)
	assert.Contains(t, err.Error(), "chmod 600")
}

func TestSessionFile_IsPrivateAndAtomic(t *testing.T) {
	path := filepath.Join(t.TempDir(), "session.json")
	require.NoError(t, profileStore{path: path}.edit(t.Context(), func(m map[string]profile) (bool, error) {
		m["dev"] = profile{URL: "http://a", Token: &profileToken{Access: "at"}}
		return true, nil
	}))
	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	entries, err := os.ReadDir(filepath.Dir(path))
	require.NoError(t, err)
	for _, e := range entries {
		assert.False(t, strings.HasSuffix(e.Name(), ".tmp"), "left %s", e.Name())
	}
}

func TestProfileStore_LockWaitHonoursTheContext(t *testing.T) {
	path := filepath.Join(t.TempDir(), "session.json")
	unlock, err := lockSessionFile(t.Context(), path)
	require.NoError(t, err)
	defer unlock()
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	err = profileStore{path: path}.edit(ctx, func(map[string]profile) (bool, error) { return true, nil })
	require.True(t, IsSessionFileError(err), "%v", err)
	assert.ErrorIs(t, err, context.DeadlineExceeded)
}
