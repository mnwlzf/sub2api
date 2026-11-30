//go:build unit

package repository

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func pricingSyncConfigRow(c service.PricingSyncConfig) *sqlmock.Rows {
	raw, _ := json.Marshal(c)
	return sqlmock.NewRows([]string{"config", "revision", "next_run_at"}).AddRow(raw, c.Revision, c.NextRunAt)
}

func TestPricingSyncRepositoryRejectsManualRunWhenDisabled(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	repo := &pricingSyncRepository{db: db}
	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT config,revision,next_run_at FROM model_pricing_sync_config WHERE id=1 FOR UPDATE`)).WillReturnRows(pricingSyncConfigRow(service.DefaultPricingSyncConfig()))
	mock.ExpectRollback()
	_, _, err = repo.StartRun(context.Background(), "manual", false, false)
	require.ErrorIs(t, err, service.ErrPricingSyncDisabled)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestPricingSyncRepositorySerializesConcurrentRuns(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	repo := &pricingSyncRepository{db: db}
	c := service.DefaultPricingSyncConfig()
	c.Enabled = true
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT config,revision,next_run_at`).WillReturnRows(pricingSyncConfigRow(c))
	mock.ExpectExec(`UPDATE model_pricing_sync_runs SET status='interrupted'`).WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery(`SELECT EXISTS`).WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	mock.ExpectRollback()
	_, _, err = repo.StartRun(context.Background(), "manual", false, false)
	require.ErrorIs(t, err, service.ErrPricingSyncBusy)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestPricingSyncRepositoryRejectsStaleConfigBeforeSavingChannel(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	repo := &pricingSyncRepository{db: db}
	c := service.DefaultPricingSyncConfig()
	c.Enabled = true
	c.Revision = 2
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT config,revision,next_run_at`).WillReturnRows(pricingSyncConfigRow(c))
	mock.ExpectRollback()
	_, err = repo.Apply(context.Background(), service.PricingSyncApply{RunID: 1, Revision: 1, ChannelID: 1})
	require.ErrorIs(t, err, service.ErrPricingSyncConflict)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestPricingSyncRepositoryRejectsConcurrentChannelEditBeforeReplacingPrices(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	repo := &pricingSyncRepository{db: db}
	c := service.DefaultPricingSyncConfig()
	c.Enabled = true
	c.Revision = 2
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT config,revision,next_run_at`).WillReturnRows(pricingSyncConfigRow(c))
	mock.ExpectQuery(`SELECT status='running'`).WithArgs(int64(1)).WillReturnRows(sqlmock.NewRows([]string{"allowed"}).AddRow(true))
	mock.ExpectQuery(`SELECT updated_at,status FROM channels`).WithArgs(int64(5)).WillReturnRows(sqlmock.NewRows([]string{"updated_at", "status"}).AddRow(time.Now(), service.StatusActive))
	mock.ExpectRollback()
	_, err = repo.Apply(context.Background(), service.PricingSyncApply{RunID: 1, Revision: 2, ChannelID: 5, ExpectedUpdatedAt: time.Now().Add(-time.Hour)})
	require.ErrorIs(t, err, service.ErrPricingSyncConflict)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestPricingSyncRepositoryRollsBackRestrictionWhenPriceWriteFails(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	repo := &pricingSyncRepository{db: db}
	c := service.DefaultPricingSyncConfig()
	c.Enabled = true
	now := time.Now()
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT config,revision,next_run_at`).WillReturnRows(pricingSyncConfigRow(c))
	mock.ExpectQuery(`SELECT status='running'`).WillReturnRows(sqlmock.NewRows([]string{"allowed"}).AddRow(true))
	mock.ExpectQuery(`SELECT updated_at,status FROM channels`).WillReturnRows(sqlmock.NewRows([]string{"updated_at", "status"}).AddRow(now, service.StatusActive))
	mock.ExpectExec(`UPDATE channels SET restrict_models=TRUE`).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery(`SELECT id,platform FROM groups`).WillReturnRows(sqlmock.NewRows([]string{"id", "platform"}).AddRow(int64(1), service.PlatformOpenAI))
	mock.ExpectQuery(`SELECT ARRAY`).WillReturnRows(sqlmock.NewRows([]string{"same"}).AddRow(true))
	mock.ExpectExec(`DELETE FROM channel_model_pricing`).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery(`INSERT INTO channel_model_pricing`).WillReturnError(errors.New("write failed"))
	mock.ExpectRollback()
	_, err = repo.Apply(context.Background(), service.PricingSyncApply{RunID: 1, ChannelID: 5, ExpectedUpdatedAt: now, GroupIDs: []int64{1}, Pricing: []service.ChannelModelPricing{{Platform: service.PlatformOpenAI, Models: []string{"test-model"}}}})
	require.ErrorContains(t, err, "write failed")
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestPricingSyncRepositoryRejectsCancelledRunBeforeChannelWrite(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	repo := &pricingSyncRepository{db: db}
	c := service.DefaultPricingSyncConfig()
	c.Enabled = true
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT config,revision,next_run_at`).WillReturnRows(pricingSyncConfigRow(c))
	mock.ExpectQuery(`SELECT status='running'`).WillReturnRows(sqlmock.NewRows([]string{"allowed"}).AddRow(false))
	mock.ExpectRollback()
	_, err = repo.Apply(context.Background(), service.PricingSyncApply{RunID: 1, ChannelID: 5})
	require.ErrorIs(t, err, service.ErrPricingSyncConflict)
	require.NoError(t, mock.ExpectationsWereMet())
}
