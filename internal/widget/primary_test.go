package widget

import (
	"context"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/internal/kernel/db"
	"altalune.id/oagent/internal/kernel/db/dbtest"
	"altalune.id/oagent/internal/kernel/tenant"
)

func TestSessionChecksReadThePrimary(t *testing.T) {
	ctx := tenant.WithOrg(context.Background(), uuid.New())
	w, wmock, err := sqlmock.New()
	require.NoError(t, err)
	r, _, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = w.Close()
		_ = r.Close()
	})
	dbtest.ExpectTx(wmock)
	wmock.ExpectQuery("SELECT").WillReturnError(errors.New("read on the primary"))
	wmock.ExpectRollback()

	_, err = NewStore(db.Pool{W: w, R: r}, "public", "").Revoked(ctx, uuid.New(), "hash")

	assert.ErrorContains(t, err, "read on the primary", "a replica may lag behind a logout")
}

func TestAdmitReadsTheWidgetFromThePrimary(t *testing.T) {
	ctx := tenant.WithOrg(context.Background(), uuid.New())
	w, wmock, err := sqlmock.New()
	require.NoError(t, err)
	r, _, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = w.Close()
		_ = r.Close()
	})
	dbtest.ExpectTx(wmock)
	wmock.ExpectQuery("SELECT").WillReturnError(errors.New("read on the primary"))
	wmock.ExpectRollback()

	_, err = NewStore(db.Pool{W: w, R: r}, "public", "").ByID(ctx, uuid.New())

	assert.ErrorContains(t, err, "read on the primary", "a replica may lag behind a switch or an epoch bump")
}
