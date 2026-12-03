//go:build unit

package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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

func TestPricingSyncRepositoryReadsAuthoritativeScheduleColumns(t *testing.T) {
	old := time.Date(2026, 12, 2, 6, 47, 40, 0, time.FixedZone("UTC+8", 8*3600))
	future := old.Add(48 * time.Hour)
	for _, tc := range []struct {
		name       string
		jsonNext   *time.Time
		columnNext *time.Time
	}{
		{"advanced column with stale JSON", &old, &future},
		{"column cleared with stale JSON", &old, nil},
		{"JSON null with scheduled column", nil, &future},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			defer db.Close()
			c := service.DefaultPricingSyncConfig()
			c.Enabled, c.Revision, c.NextRunAt = true, 2, tc.jsonNext
			raw, err := json.Marshal(c)
			require.NoError(t, err)
			mock.ExpectQuery(`SELECT config,revision,next_run_at`).WillReturnRows(sqlmock.NewRows([]string{"config", "revision", "next_run_at"}).AddRow(raw, 7, tc.columnNext))
			got, err := (&pricingSyncRepository{db: db}).GetConfig(context.Background())
			require.NoError(t, err)
			require.Equal(t, int64(7), got.Revision)
			if tc.columnNext == nil {
				require.Nil(t, got.NextRunAt)
			} else {
				require.NotNil(t, got.NextRunAt)
				require.True(t, tc.columnNext.Equal(*got.NextRunAt), "schedule must use column %v, got %v", tc.columnNext, got.NextRunAt)
			}
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestPricingSyncRepositoryScheduledRunRespectsAdvancedColumn(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	c := service.DefaultPricingSyncConfig()
	c.Enabled = true
	old, next := time.Now().Add(-48*time.Hour), time.Now().Add(24*time.Hour)
	c.NextRunAt = &old
	raw, err := json.Marshal(c)
	require.NoError(t, err)
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT config,revision,next_run_at`).WillReturnRows(sqlmock.NewRows([]string{"config", "revision", "next_run_at"}).AddRow(raw, c.Revision, next))
	mock.ExpectRollback()
	_, got, err := (&pricingSyncRepository{db: db}).StartRun(context.Background(), "scheduled", false, true)
	require.ErrorIs(t, err, service.ErrPricingSyncBusy)
	require.True(t, next.Equal(*got.NextRunAt))
	require.NoError(t, mock.ExpectationsWereMet())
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

func TestPricingSyncRepositoryPersistsTemporaryScopeWithoutSavingTaskSettings(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	c := service.DefaultPricingSyncConfig()
	c.GroupIDs = []int64{9}
	scope := &service.PricingSyncScope{GroupIDs: []int64{1, 2}, Platforms: []string{"openai"}, AccountTypes: []string{"apikey"}, ConnectionTypes: []string{"relay_api"}}
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT config,revision,next_run_at`).WillReturnRows(pricingSyncConfigRow(c))
	mock.ExpectExec(`UPDATE model_pricing_sync_runs SET status='interrupted'`).WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery(`SELECT EXISTS`).WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(false))
	mock.ExpectQuery(`INSERT INTO model_pricing_sync_runs`).WithArgs(true).WillReturnRows(sqlmock.NewRows([]string{"id", "started_at", "heartbeat_at"}).AddRow(10, time.Now(), time.Now()))
	mock.ExpectExec(`UPDATE model_pricing_sync_runs SET result=`).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	run, saved, err := (&pricingSyncRepository{db: db}).StartRun(context.Background(), "preview", true, false, scope)
	require.NoError(t, err)
	require.Equal(t, scope, run.Scope)
	require.True(t, run.ScopeOverridden)
	require.Equal(t, []int64{9}, saved.GroupIDs)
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
	mock.ExpectQuery(`SELECT status='running'`).WithArgs(int64(1)).WillReturnRows(sqlmock.NewRows([]string{"allowed", "scope"}).AddRow(true, nil))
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
	mock.ExpectQuery(`SELECT status='running'`).WillReturnRows(sqlmock.NewRows([]string{"allowed", "scope"}).AddRow(true, nil))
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
	mock.ExpectQuery(`SELECT status='running'`).WillReturnRows(sqlmock.NewRows([]string{"allowed", "scope"}).AddRow(false, nil))
	mock.ExpectRollback()
	_, err = repo.Apply(context.Background(), service.PricingSyncApply{RunID: 1, ChannelID: 5})
	require.ErrorIs(t, err, service.ErrPricingSyncConflict)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestPricingSyncRepositoryUsesRecordedScopeForApplyInsteadOfSavedSchedule(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	c := service.DefaultPricingSyncConfig()
	c.Enabled = true
	c.GroupIDs, c.Platforms = []int64{9}, []string{"anthropic"}
	scope, err := json.Marshal(service.PricingSyncScope{GroupIDs: []int64{1}, Platforms: []string{"openai"}})
	require.NoError(t, err)
	now := time.Now()
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT config,revision,next_run_at`).WillReturnRows(pricingSyncConfigRow(c))
	mock.ExpectQuery(`SELECT status='running'`).WillReturnRows(sqlmock.NewRows([]string{"allowed", "scope"}).AddRow(true, scope))
	mock.ExpectQuery(`SELECT updated_at,status FROM channels`).WillReturnRows(sqlmock.NewRows([]string{"updated_at", "status"}).AddRow(now, service.StatusActive))
	mock.ExpectExec(`UPDATE channels SET restrict_models=TRUE`).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery(`SELECT id,platform FROM groups`).WillReturnRows(sqlmock.NewRows([]string{"id", "platform"}).AddRow(int64(1), service.PlatformOpenAI))
	mock.ExpectQuery(`SELECT ARRAY`).WillReturnRows(sqlmock.NewRows([]string{"same"}).AddRow(true))
	// Reaching the price write proves both dimensions used the run's snapshot.
	mock.ExpectExec(`DELETE FROM channel_model_pricing`).WillReturnError(errors.New("reached price write"))
	mock.ExpectRollback()
	_, err = (&pricingSyncRepository{db: db}).Apply(context.Background(), service.PricingSyncApply{RunID: 1, ChannelID: 5, ExpectedUpdatedAt: now, GroupIDs: []int64{1}, Pricing: []service.ChannelModelPricing{{Platform: service.PlatformOpenAI, Models: []string{"test-model"}}}})
	require.ErrorContains(t, err, "reached price write")
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestPricingSyncRepositoryUnchangedSaveDoesNotInterruptOrReschedule(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	c := service.DefaultPricingSyncConfig()
	c.Enabled = true
	c.GroupIDs, c.Platforms = []int64{2, 1}, []string{"openai", "anthropic"}
	next := time.Now().Add(time.Hour)
	c.NextRunAt = &next
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT config,revision,next_run_at`).WillReturnRows(pricingSyncConfigRow(c))
	mock.ExpectCommit()
	c.GroupIDs, c.Platforms, c.LockedModels = []int64{1, 2, 1}, []string{"anthropic", "openai"}, nil
	saved, err := (&pricingSyncRepository{db: db}).SaveConfig(context.Background(), c)
	require.NoError(t, err)
	require.Equal(t, c.Revision, saved.Revision)
	require.True(t, c.NextRunAt.Equal(*saved.NextRunAt))
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestPricingSyncRepositorySaveAndStopAreAtomic(t *testing.T) {
	for _, failStop := range []bool{false, true} {
		t.Run(fmt.Sprintf("stop_error_%t", failStop), func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			defer db.Close()
			c := service.DefaultPricingSyncConfig()
			mock.ExpectBegin()
			mock.ExpectQuery(`SELECT config,revision,next_run_at`).WillReturnRows(pricingSyncConfigRow(c))
			mock.ExpectExec(`UPDATE model_pricing_sync_config SET config=`).WillReturnResult(sqlmock.NewResult(0, 1))
			if failStop {
				mock.ExpectExec(regexp.QuoteMeta(pricingSyncStopSQL)).WithArgs("configuration_changed").WillReturnError(errors.New("stop write failed"))
				mock.ExpectRollback()
			} else {
				mock.ExpectExec(regexp.QuoteMeta(pricingSyncStopSQL)).WithArgs("configuration_changed").WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectCommit()
			}
			c.Enabled = true
			saved, err := (&pricingSyncRepository{db: db}).SaveConfig(context.Background(), c)
			if failStop {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
				require.Equal(t, int64(1), saved.Revision)
			}
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestPricingSyncRepositoryRestartDeferralIsFenced(t *testing.T) {
	for _, affected := range []int64{0, 1} {
		db, mock, err := sqlmock.New()
		require.NoError(t, err)
		c := service.DefaultPricingSyncConfig()
		c.Revision = 9
		due, next := time.Now().Add(-time.Hour), time.Now().Add(time.Hour)
		c.NextRunAt = &due
		mock.ExpectExec(`UPDATE model_pricing_sync_config SET next_run_at=.*revision=\$2 AND next_run_at IS NOT DISTINCT FROM \$3`).WithArgs(next, c.Revision, c.NextRunAt).WillReturnResult(sqlmock.NewResult(0, affected))
		err = (&pricingSyncRepository{db: db}).DeferNextRun(context.Background(), c, next)
		if affected == 0 {
			require.ErrorIs(t, err, service.ErrPricingSyncConflict)
		} else {
			require.NoError(t, err)
		}
		require.NoError(t, mock.ExpectationsWereMet())
		_ = db.Close()
	}
}

func TestPricingSyncRepositoryStopIsIdempotentAndDefersOnlyOnce(t *testing.T) {
	for _, affected := range []int64{0, 1} {
		db, mock, err := sqlmock.New()
		require.NoError(t, err)
		c := service.DefaultPricingSyncConfig()
		c.Enabled = true
		mock.ExpectBegin()
		mock.ExpectQuery(`SELECT config,revision,next_run_at`).WillReturnRows(pricingSyncConfigRow(c))
		mock.ExpectExec(regexp.QuoteMeta(pricingSyncStopSQL+` AND id=$2 AND NOT cancel_requested`)).WithArgs("manual_stop", int64(7)).WillReturnResult(sqlmock.NewResult(0, affected))
		if affected == 1 {
			mock.ExpectExec(`UPDATE model_pricing_sync_config SET next_run_at=GREATEST\(COALESCE`).WithArgs(c.IntervalMinutes).WillReturnResult(sqlmock.NewResult(0, 1))
		}
		mock.ExpectCommit()
		require.NoError(t, (&pricingSyncRepository{db: db}).RequestStop(context.Background(), 7))
		require.NoError(t, mock.ExpectationsWereMet())
		_ = db.Close()
	}
}

func TestPricingSyncRepositoryNewGroupCannotBypassManualStopDeferral(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	c := service.DefaultPricingSyncConfig()
	c.Enabled, c.ScheduleNote = true, "manual_stop_deferred"
	next := time.Now().Add(time.Hour)
	c.NextRunAt = &next
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT config,revision,next_run_at`).WillReturnRows(pricingSyncConfigRow(c))
	mock.ExpectRollback()
	_, _, err = (&pricingSyncRepository{db: db}).StartRun(context.Background(), "new_group", false, false)
	require.ErrorIs(t, err, service.ErrPricingSyncBusy)
	require.NoError(t, mock.ExpectationsWereMet())
}
