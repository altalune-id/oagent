package oauthgrant

import (
	"fmt"

	"github.com/google/uuid"

	"altalune.id/oagent/sealer"
)

// SECURITY: each AAD binds a sealed value to its org and row, so bytes copied to another row, org or purpose never open.
func aad(orgID, id uuid.UUID, purpose string) []byte {
	return []byte("oauthgrant:" + orgID.String() + ":" + id.String() + ":" + purpose)
}

func verifierAAD(orgID, pendingID uuid.UUID) []byte { return aad(orgID, pendingID, "verifier") }
func refreshAAD(orgID, grantID uuid.UUID) []byte    { return aad(orgID, grantID, "refresh") }
func accessAAD(orgID, grantID uuid.UUID) []byte     { return aad(orgID, grantID, "access") }
func revokeAAD(orgID, entryID uuid.UUID) []byte     { return aad(orgID, entryID, "revoke") }

func seal(sl sealer.Sealer, plain string, aad []byte) ([]byte, error) {
	sealed, err := sl.Seal([]byte(plain), aad)
	if err != nil {
		return nil, fmt.Errorf("oauthgrant.seal: %w", err)
	}
	return sealed, nil
}

func open(sl sealer.Sealer, sealed, aad []byte) (string, error) {
	plain, err := sl.Open(sealed, aad)
	if err != nil {
		return "", fmt.Errorf("oauthgrant.open: %w", err)
	}
	return string(plain), nil
}

func sealVerifier(sl sealer.Sealer, orgID, id uuid.UUID, v string) ([]byte, error) {
	return seal(sl, v, verifierAAD(orgID, id))
}

func openVerifier(sl sealer.Sealer, orgID, id uuid.UUID, b []byte) (string, error) {
	return open(sl, b, verifierAAD(orgID, id))
}

func sealRefresh(sl sealer.Sealer, orgID, id uuid.UUID, v string) ([]byte, error) {
	return seal(sl, v, refreshAAD(orgID, id))
}

func openRefresh(sl sealer.Sealer, orgID, id uuid.UUID, b []byte) (string, error) {
	return open(sl, b, refreshAAD(orgID, id))
}

func sealAccess(sl sealer.Sealer, orgID, id uuid.UUID, v string) ([]byte, error) {
	return seal(sl, v, accessAAD(orgID, id))
}

func openAccess(sl sealer.Sealer, orgID, id uuid.UUID, b []byte) (string, error) {
	return open(sl, b, accessAAD(orgID, id))
}

func sealRevoke(sl sealer.Sealer, orgID, id uuid.UUID, v string) ([]byte, error) {
	return seal(sl, v, revokeAAD(orgID, id))
}

func openRevoke(sl sealer.Sealer, orgID, id uuid.UUID, b []byte) (string, error) {
	return open(sl, b, revokeAAD(orgID, id))
}
