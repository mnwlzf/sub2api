package service

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"
)

type countingLeaderLockCache struct {
	acquireCalls int
}

func (c *countingLeaderLockCache) TryAcquireLeaderLock(context.Context, string, string, time.Duration) (bool, error) {
	c.acquireCalls++
	return false, nil
}

func (c *countingLeaderLockCache) ReleaseLeaderLock(context.Context, string, string) error {
	return nil
}

func TestBalanceReminderLeaderLockPrefersDatabaseAdvisoryLock(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	mock.ExpectQuery("SELECT pg_try_advisory_lock").WithArgs(sqlmock.AnyArg()).
		WillReturnRows(sqlmock.NewRows([]string{"pg_try_advisory_lock"}).AddRow(true))
	mock.ExpectExec("SELECT pg_advisory_unlock").WithArgs(sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 0))
	cache := &countingLeaderLockCache{}

	release, acquired := tryAcquireBalanceReminderLeaderLock(
		context.Background(), cache, db, balanceReminderLeaderLockKey, "instance-1", time.Minute,
	)
	require.True(t, acquired)
	require.NotNil(t, release)
	require.Zero(t, cache.acquireCalls, "PostgreSQL advisory lock should take precedence over Redis")
	release()
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestBalanceReminderLeaderLockFallsBackToCacheWithoutDatabase(t *testing.T) {
	cache := &countingLeaderLockCache{}
	release, acquired := tryAcquireBalanceReminderLeaderLock(
		context.Background(), cache, nil, balanceReminderLeaderLockKey, "instance-1", time.Minute,
	)
	require.False(t, acquired)
	require.Nil(t, release)
	require.Equal(t, 1, cache.acquireCalls)
}
