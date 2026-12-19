package db

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/internal/kernel/tenant"
)

func mockPool(t *testing.T) (Pool, sqlmock.Sqlmock) {
	t.Helper()
	pool, wmock, _ := mockPools(t)
	return pool, wmock
}

func mockPools(t *testing.T) (Pool, sqlmock.Sqlmock, sqlmock.Sqlmock) {
	t.Helper()
	w, wmock, err := sqlmock.New()
	require.NoError(t, err)
	r, rmock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = w.Close()
		_ = r.Close()
	})
	return Pool{W: w, R: r}, wmock, rmock
}

func TestRunInTx_NilPool(t *testing.T) {
	err := RunInTx(context.Background(), Pool{}, func(context.Context) error { return nil })
	assert.Error(t, err)
}

func TestRunInTx_Commit(t *testing.T) {
	pool, mock := mockPool(t)
	mock.ExpectBegin()
	expectScope(mock, tenant.Context{})
	mock.ExpectCommit()

	err := RunInTx(context.Background(), pool, func(ctx context.Context) error {
		_, ok := CurrentTx(ctx)
		assert.True(t, ok)
		return nil
	})
	require.NoError(t, err)
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestRunInTx_Rollback(t *testing.T) {
	pool, mock := mockPool(t)
	mock.ExpectBegin()
	expectScope(mock, tenant.Context{})
	mock.ExpectRollback()

	err := RunInTx(context.Background(), pool, func(context.Context) error {
		return errors.New("boom")
	})
	assert.Error(t, err)
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestRunInTx_BeginError(t *testing.T) {
	pool, mock := mockPool(t)
	mock.ExpectBegin().WillReturnError(errors.New("no tx"))

	err := RunInTx(context.Background(), pool, func(context.Context) error { return nil })
	assert.Error(t, err)
}

func TestRunInTx_NestedJoinsAndCommitsOnce(t *testing.T) {
	pool, mock := mockPool(t)
	mock.ExpectBegin()
	expectScope(mock, tenant.Context{})
	mock.ExpectCommit()

	err := RunInTx(context.Background(), pool, func(ctx context.Context) error {
		outer, _ := CurrentTx(ctx)
		return RunInTx(ctx, pool, func(ctx context.Context) error {
			inner, ok := CurrentTx(ctx)
			require.True(t, ok)
			assert.Same(t, outer, inner, "a nested unit of work must join the outer transaction")
			return nil
		})
	})
	require.NoError(t, err)
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestRunInTx_NestedErrorRollsBackTheOuter(t *testing.T) {
	pool, mock := mockPool(t)
	mock.ExpectBegin()
	expectScope(mock, tenant.Context{})
	mock.ExpectRollback()
	boom := errors.New("boom")

	err := RunInTx(context.Background(), pool, func(ctx context.Context) error {
		return RunInTx(ctx, pool, func(context.Context) error { return boom })
	})
	require.ErrorIs(t, err, boom)
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestInTx_OwnsATransactionWhenNoneIsAmbient(t *testing.T) {
	pool, mock := mockPool(t)
	mock.ExpectBegin()
	expectScope(mock, tenant.Context{})
	mock.ExpectCommit()

	require.NoError(t, InTx(context.Background(), pool, func(tx *sql.Tx) error {
		assert.NotNil(t, tx)
		return nil
	}))
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestInTx_RollsBackItsOwnTransactionOnError(t *testing.T) {
	pool, mock := mockPool(t)
	mock.ExpectBegin()
	expectScope(mock, tenant.Context{})
	mock.ExpectRollback()
	boom := errors.New("boom")

	require.ErrorIs(t, InTx(context.Background(), pool, func(*sql.Tx) error { return boom }), boom)
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestInTx_RollsBackItsOwnTransactionOnPanic(t *testing.T) {
	pool, mock := mockPool(t)
	mock.ExpectBegin()
	expectScope(mock, tenant.Context{})
	mock.ExpectRollback()

	assert.Panics(t, func() {
		_ = InTx(context.Background(), pool, func(*sql.Tx) error { panic("boom") })
	})
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestInTx_ReportsACommitFailure(t *testing.T) {
	pool, mock := mockPool(t)
	mock.ExpectBegin()
	expectScope(mock, tenant.Context{})
	mock.ExpectCommit().WillReturnError(errors.New("lost"))

	err := InTx(context.Background(), pool, func(*sql.Tx) error { return nil })
	require.Error(t, err)
	assert.Contains(t, err.Error(), "db: commit")
}

func TestInTx_JoinsTheAmbientTransaction(t *testing.T) {
	pool, mock := mockPool(t)
	mock.ExpectBegin()
	expectScope(mock, tenant.Context{})
	mock.ExpectCommit()

	err := RunInTx(context.Background(), pool, func(ctx context.Context) error {
		outer, _ := CurrentTx(ctx)
		return InTx(ctx, pool, func(tx *sql.Tx) error {
			assert.Same(t, outer, tx, "InTx must join, never begin or commit, an ambient transaction")
			return nil
		})
	})
	require.NoError(t, err)
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestInTx_NilPool(t *testing.T) {
	assert.Error(t, InTx(context.Background(), Pool{}, func(*sql.Tx) error { return nil }))
}

func TestNewTransactor_RunsAUnitOfWork(t *testing.T) {
	pool, mock := mockPool(t)
	mock.ExpectBegin()
	expectScope(mock, tenant.Context{})
	mock.ExpectCommit()
	uow := NewTransactor(pool)

	require.NoError(t, uow.RunInTx(context.Background(), func(ctx context.Context) error {
		_, ok := CurrentTx(ctx)
		assert.True(t, ok)
		return uow.RunInTx(ctx, func(context.Context) error { return nil })
	}))
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestContextWithTx(t *testing.T) {
	_, ok := CurrentTx(context.Background())
	assert.False(t, ok)

	ctx := ContextWithTx(context.Background(), nil)
	_, ok = CurrentTx(ctx)
	assert.True(t, ok)
}

func TestAfterCommit_RunsAfterCommit(t *testing.T) {
	pool, mock := mockPool(t)
	mock.ExpectBegin()
	expectScope(mock, tenant.Context{})
	mock.ExpectCommit()

	ran := 0
	err := RunInTx(context.Background(), pool, func(ctx context.Context) error {
		AfterCommit(ctx, func() { ran++ })
		assert.Zero(t, ran, "a hook waits for the commit")
		return nil
	})
	require.NoError(t, err)
	assert.Equal(t, 1, ran)
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestAfterCommit_SkippedOnRollback(t *testing.T) {
	pool, mock := mockPool(t)
	mock.ExpectBegin()
	expectScope(mock, tenant.Context{})
	mock.ExpectRollback()

	ran := 0
	err := RunInTx(context.Background(), pool, func(ctx context.Context) error {
		AfterCommit(ctx, func() { ran++ })
		return errors.New("boom")
	})
	require.Error(t, err)
	assert.Zero(t, ran)
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestAfterCommit_SkippedOnCommitError(t *testing.T) {
	pool, mock := mockPool(t)
	mock.ExpectBegin()
	expectScope(mock, tenant.Context{})
	mock.ExpectCommit().WillReturnError(errors.New("serialization failure"))

	ran := 0
	err := RunInTx(context.Background(), pool, func(ctx context.Context) error {
		AfterCommit(ctx, func() { ran++ })
		return nil
	})
	require.Error(t, err)
	assert.Zero(t, ran)
}

func TestAfterCommit_NestedRunsOnceAfterTheOuterCommit(t *testing.T) {
	pool, mock := mockPool(t)
	mock.ExpectBegin()
	expectScope(mock, tenant.Context{})
	mock.ExpectCommit()

	ran := 0
	err := RunInTx(context.Background(), pool, func(ctx context.Context) error {
		if err := RunInTx(ctx, pool, func(ctx context.Context) error {
			return InTx(ctx, pool, func(*sql.Tx) error {
				AfterCommit(ctx, func() { ran++ })
				return nil
			})
		}); err != nil {
			return err
		}
		assert.Zero(t, ran, "an inner unit of work does not commit")
		return nil
	})
	require.NoError(t, err)
	assert.Equal(t, 1, ran)
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestAfterCommit_RunsAtOnceWithoutATransaction(t *testing.T) {
	ran := 0
	AfterCommit(context.Background(), func() { ran++ })
	assert.Equal(t, 1, ran)
}

type otherKey struct{}

func TestWithReadOnly_SurvivesDerivedContext(t *testing.T) {
	assert.False(t, ReadOnly(context.Background()))
	marked := WithReadOnly(context.Background())
	assert.True(t, ReadOnly(context.WithValue(marked, otherKey{}, 1)))
	assert.True(t, ReadOnly(tenant.WithOrg(marked, uuid.New())))
}
