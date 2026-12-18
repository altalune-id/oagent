package session

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/sealer"
)

func newSealer(t *testing.T) sealer.Sealer {
	t.Helper()
	key, err := sealer.GenerateKey()
	require.NoError(t, err)
	s, err := sealer.New(key)
	require.NoError(t, err)
	return s
}

func TestCodec_RoundTrip(t *testing.T) {
	s := newSealer(t)
	p := Principal{UserID: uuid.New(), Email: "a@example.com", Source: SourceLocal, ActiveOrgID: uuid.New()}
	blob, err := sealPrincipal(s, "sid-rt", p)
	require.NoError(t, err)
	got, err := openPrincipal(s, "sid-rt", blob)
	require.NoError(t, err)
	assert.Equal(t, p.UserID, got.UserID)
	assert.Equal(t, p.ActiveOrgID, got.ActiveOrgID)
}

// SECURITY: a stored payload naming the system source never opens, so no cookie becomes the stdio principal.
func TestCodec_RefusesASystemPrincipal(t *testing.T) {
	s := newSealer(t)
	for name, p := range map[string]Principal{
		"built":     System(uuid.New()),
		"from text": {Source: Source("system"), UserID: uuid.New()},
	} {
		blob, err := sealPrincipal(s, "sid-sys", p)
		require.NoError(t, err)
		got, err := openPrincipal(s, "sid-sys", blob)
		assert.True(t, IsSystemSessionError(err), "%s: got %v", name, err)
		assert.Empty(t, got.Source, name)
	}
}

func TestCodec_BoundToSID(t *testing.T) {
	s := newSealer(t)
	blob, err := sealPrincipal(s, "sid-1", Principal{UserID: uuid.New()})
	require.NoError(t, err)
	_, err = openPrincipal(s, "sid-2", blob)
	assert.True(t, sealer.IsOpenFailedError(err), "a payload copied to another sid must not open; got %v", err)
}

func TestCodec_Tampered(t *testing.T) {
	s := newSealer(t)
	blob, err := sealPrincipal(s, "sid-1", Principal{UserID: uuid.New()})
	require.NoError(t, err)
	blob[len(blob)-1] ^= 0xff
	_, err = openPrincipal(s, "sid-1", blob)
	assert.True(t, sealer.IsOpenFailedError(err), "got %v", err)
}

func TestCodec_SealUnavailable(t *testing.T) {
	_, err := sealPrincipal(sealer.Disabled(), "sid-2", Principal{UserID: uuid.New()})
	assert.True(t, sealer.IsUnavailableError(err), "got %v", err)
}

func TestCodec_OpenRejectsNonPrincipal(t *testing.T) {
	s := newSealer(t)
	blob, err := s.Seal([]byte("not json"), []byte("sid-1"))
	require.NoError(t, err)
	_, err = openPrincipal(s, "sid-1", blob)
	require.Error(t, err)
	assert.False(t, sealer.IsOpenFailedError(err))
}

func TestCodec_SupportRoundTrips(t *testing.T) {
	s := newSealer(t)
	sup := &Support{OrgID: uuid.New(), Reason: "ticket 42", Mode: SupportRead, ExpiresAt: time.Now().Add(time.Hour).UTC().Truncate(time.Second)}
	blob, err := sealPrincipal(s, "sid-sup", Principal{UserID: uuid.New(), Source: SourceLocal, Support: sup})
	require.NoError(t, err)
	got, err := openPrincipal(s, "sid-sup", blob)
	require.NoError(t, err)
	require.NotNil(t, got.Support)
	assert.Equal(t, *sup, *got.Support)

	blob, err = sealPrincipal(s, "sid-none", Principal{UserID: uuid.New(), Source: SourceLocal})
	require.NoError(t, err)
	got, err = openPrincipal(s, "sid-none", blob)
	require.NoError(t, err)
	assert.Nil(t, got.Support)
}

// SECURITY: staff is checked on every request, so a stored payload never claims it.
func TestCodec_StaffNeverPersisted(t *testing.T) {
	s := newSealer(t)
	blob, err := sealPrincipal(s, "sid-staff", Principal{UserID: uuid.New(), Source: SourceLocal, Staff: true})
	require.NoError(t, err)
	got, err := openPrincipal(s, "sid-staff", blob)
	require.NoError(t, err)
	assert.False(t, got.Staff)
	plain, err := s.Open(blob, []byte("sid-staff"))
	require.NoError(t, err)
	assert.NotContains(t, string(plain), "Staff")
}
