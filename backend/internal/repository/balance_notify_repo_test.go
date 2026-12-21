package repository

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestBalanceNotifyRepositoryClaimCycle(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	mock.ExpectQuery("UPDATE users").WithArgs(int64(7), 10.0, "new-key", int64(60000)).
		WillReturnRows(sqlmock.NewRows([]string{"balance_notify_cycle_key"}).AddRow("stored-key"))

	key, claimed, err := NewBalanceNotifyRepository(db).ClaimBalanceNotifyCycle(
		context.Background(), 7, 10, "new-key", time.Minute,
	)
	require.NoError(t, err)
	require.True(t, claimed)
	require.Equal(t, "stored-key", key)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestBalanceNotifyRepositoryListsOnlyLowPendingCandidates(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	mock.ExpectQuery("balance < \\(").WithArgs(10.0, int64(7), 200).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(8).AddRow(9))

	ids, err := NewBalanceNotifyRepository(db).ListBalanceNotifyCandidateIDs(
		context.Background(), 7, 200, 10,
	)
	require.NoError(t, err)
	require.Equal(t, []int64{8, 9}, ids)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestBalanceNotifyRepositoryResetsRecoveredCycles(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	mock.ExpectExec("balance_notify_cycle_key IS NOT NULL").WithArgs(10.0).
		WillReturnResult(sqlmock.NewResult(0, 2))

	require.NoError(t, NewBalanceNotifyRepository(db).ResetRecoveredBalanceNotifyCycles(context.Background(), 10))
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestBalanceNotifyRepositoryClaimCycleRespectsEligibility(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	// ClaimBalanceNotifyCycle's SQL contains all eligibility/lease guards. When
	// none of them matches PostgreSQL returns no row and the cycle is not claimed.
	mock.ExpectQuery("balance_notify_eligible_at IS NOT NULL").
		WillReturnRows(sqlmock.NewRows([]string{"balance_notify_cycle_key"}))

	key, claimed, err := NewBalanceNotifyRepository(db).ClaimBalanceNotifyCycle(
		context.Background(), 7, 10, "k", time.Minute,
	)
	require.NoError(t, err)
	require.False(t, claimed)
	require.Empty(t, key)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestBalanceNotifyRepositoryListLogsFiltersAndOmitsBody(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	created := time.Now().UTC()
	userID := int64(7)
	mock.ExpectQuery("SELECT COUNT").WithArgs("%alice%", "failed", "scheduled").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	mock.ExpectQuery("SELECT").WithArgs("%alice%", "failed", "scheduled", 20, 20).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "user_id", "username", "account_email", "recipient_email", "balance", "threshold",
			"threshold_type", "trigger_source", "status", "subject", "body", "error_message", "created_at", "sent_at",
		}).AddRow(
			11, userID, "Alice", "alice@example.com", "alice@example.com", 2.0, 10.0,
			"fixed", "scheduled", "failed", "Low balance", "secret body", "smtp down", created, nil,
		))

	items, total, err := NewBalanceNotifyRepository(db).ListBalanceNotifyEmailLogs(context.Background(), service.BalanceNotifyEmailFilter{
		Page: 2, PageSize: 20, Query: "alice", Status: "failed", TriggerSource: "scheduled",
	})
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Len(t, items, 1)
	require.Empty(t, items[0].Body)
	require.Equal(t, "failed", items[0].Status)
	require.Equal(t, 2.0, items[0].Balance)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestBalanceNotifyRepositoryGetLogNotFound(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	mock.ExpectQuery("FROM balance_notify_email_logs").
		WithArgs(int64(99)).WillReturnError(sql.ErrNoRows)

	_, err = NewBalanceNotifyRepository(db).GetBalanceNotifyEmailLog(context.Background(), 99)
	require.ErrorIs(t, err, service.ErrBalanceNotifyEmailNotFound)
}
