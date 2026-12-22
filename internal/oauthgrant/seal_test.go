package oauthgrant

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/sealer"
)

func testSealer(t *testing.T) sealer.Sealer {
	t.Helper()
	key, err := sealer.GenerateKey()
	require.NoError(t, err)
	sl, err := sealer.New(key)
	require.NoError(t, err)
	return sl
}

func TestSeal_AADBindsRowAndOrg(t *testing.T) {
	sl := testSealer(t)
	org, otherOrg := uuid.New(), uuid.New()
	grantA, grantB := uuid.New(), uuid.New()

	sealed, err := sealRefresh(sl, org, grantA, "refresh-tok")
	require.NoError(t, err)

	got, err := openRefresh(sl, org, grantA, sealed)
	require.NoError(t, err)
	require.Equal(t, "refresh-tok", got)

	_, err = openRefresh(sl, org, grantB, sealed)
	require.Error(t, err)
	_, err = openRefresh(sl, otherOrg, grantA, sealed)
	require.Error(t, err)
	_, err = openAccess(sl, org, grantA, sealed)
	require.Error(t, err)
}

func TestSeal_AADStrings(t *testing.T) {
	org, id := uuid.New(), uuid.New()
	require.Equal(t, "oauthgrant:"+org.String()+":"+id.String()+":verifier", string(verifierAAD(org, id)))
	require.Equal(t, "oauthgrant:"+org.String()+":"+id.String()+":refresh", string(refreshAAD(org, id)))
	require.Equal(t, "oauthgrant:"+org.String()+":"+id.String()+":access", string(accessAAD(org, id)))
	require.Equal(t, "oauthgrant:"+org.String()+":"+id.String()+":revoke", string(revokeAAD(org, id)))
}
