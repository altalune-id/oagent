package db

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/internal/kernel/tenant"
	"altalune.id/oagent/pg"
)

func TestLockInTx(t *testing.T) {
	sqlDB, mock, err := sqlmock.New()
	require.NoError(t, err)
	mock.ExpectBegin()
	expectScope(mock, tenant.Context{})
	mock.ExpectExec("SELECT pg_advisory_xact_lock").WithArgs(pg.LockKey("install")).WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectCommit()

	err = RunInTx(context.Background(), Pool{W: sqlDB, R: sqlDB}, func(ctx context.Context) error {
		return LockInTx(ctx, "install")
	})
	require.NoError(t, err)
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestLockInTx_NoTx(t *testing.T) {
	assert.Error(t, LockInTx(context.Background(), "install"))
}

func TestSetLockTimeoutInTx(t *testing.T) {
	sqlDB, mock, err := sqlmock.New()
	require.NoError(t, err)
	mock.ExpectBegin()
	expectScope(mock, tenant.Context{})
	mock.ExpectExec("SELECT set_config").WithArgs("15s").WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectCommit()

	err = RunInTx(context.Background(), Pool{W: sqlDB, R: sqlDB}, func(ctx context.Context) error {
		return SetLockTimeoutInTx(ctx, "15s")
	})
	require.NoError(t, err)
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestSetLockTimeoutInTx_NoTx(t *testing.T) {
	assert.Error(t, SetLockTimeoutInTx(context.Background(), "15s"))
}
