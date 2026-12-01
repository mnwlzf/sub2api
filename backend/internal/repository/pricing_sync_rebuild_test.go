//go:build unit

package repository

import (
	"context"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func expectPricingSyncRemovalAccounts(mock sqlmock.Sqlmock, now time.Time, rows *sqlmock.Rows) {
	mock.ExpectExec(`SET LOCAL lock_timeout = '5s'`).WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectExec(`LOCK TABLE account_groups IN SHARE MODE`).WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectExec(`LOCK TABLE channel_groups IN SHARE MODE`).WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery(`SELECT ARRAY`).WillReturnRows(sqlmock.NewRows([]string{"same"}).AddRow(true))
	mock.ExpectQuery(`SELECT updated_at FROM groups`).WithArgs(int64(1)).WillReturnRows(sqlmock.NewRows([]string{"updated_at"}).AddRow(now))
	mock.ExpectQuery(`SELECT ag.group_id,a.id`).WillReturnRows(rows)
}

func removalAccountRows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{"group_id", "id", "platform", "type", "credentials", "extra", "status", "schedulable", "proxy_id", "expires_at", "rate_limit_reset_at", "overload_until", "temp_unschedulable_until"})
}

func TestPricingSyncRemovalSnapshotRejectsChangedCredentialsOrMembership(t *testing.T) {
	for _, kind := range []string{"same", "credential_edit", "new_member", "removed_member", "scheduling_disabled"} {
		t.Run(kind, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			defer db.Close()
			now := time.Now()
			a := service.Account{ID: 7, Platform: "openai", Type: "apikey", Status: "active", Schedulable: true, Credentials: map[string]any{"api_key": "secret"}}
			plan := service.PricingSyncApply{ChannelID: 10, GroupIDs: []int64{1}, GroupStates: map[int64]time.Time{1: now}, AccountStates: map[int64]map[int64]string{1: {7: service.PricingSyncAccountState(&a)}}, Rebuild: &service.PricingSyncRebuild{Complete: true}}
			rows := removalAccountRows()
			credentials := `{"api_key":"secret"}`
			schedulable := true
			if kind == "credential_edit" {
				credentials = `{"api_key":"changed"}`
			}
			if kind == "scheduling_disabled" {
				schedulable = false
			}
			if kind != "removed_member" {
				rows.AddRow(1, 7, "openai", "apikey", credentials, nil, "active", schedulable, nil, nil, nil, nil, nil)
			}
			if kind == "new_member" {
				rows.AddRow(1, 8, "openai", "apikey", credentials, nil, "active", true, nil, nil, nil, nil, nil)
			}
			mock.ExpectBegin()
			expectPricingSyncRemovalAccounts(mock, now, rows)
			mock.ExpectRollback()
			tx, err := db.Begin()
			require.NoError(t, err)
			err = checkPricingSyncRemovalSnapshot(context.Background(), tx, plan)
			if kind == "same" {
				require.NoError(t, err)
			} else {
				require.ErrorIs(t, err, service.ErrPricingSyncConflict)
			}
			require.NoError(t, tx.Rollback())
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

type safePricingRemovalAudit struct{}

func (safePricingRemovalAudit) Match(value driver.Value) bool {
	raw, ok := value.(string)
	if !ok || strings.Contains(raw, "api_key") {
		return false
	}
	var commit service.PricingSyncChannelCommit
	return json.Unmarshal([]byte(raw), &commit) == nil && len(commit.Before) == 1 && len(commit.After) == 1 && len(commit.Removed) == 1 && commit.Removed[0].Before != nil && commit.Rebuild.Status == "saved"
}

func TestPricingSyncRemovalAuditCommitsWithPricesOrRollsBackEverything(t *testing.T) {
	for _, auditFails := range []bool{true, false} {
		t.Run(map[bool]string{true: "audit_failed", false: "committed"}[auditFails], func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			defer db.Close()
			now := time.Now()
			c := service.DefaultPricingSyncConfig()
			c.Enabled = true
			a := service.Account{ID: 7, Platform: "openai", Type: "apikey", Status: "active", Schedulable: true}
			old := service.ChannelModelPricing{Platform: "openai", Models: []string{"gone"}, AllowAutoPricing: true}
			plan := service.PricingSyncApply{RunID: 1, ChannelID: 10, Name: "channel", ExpectedUpdatedAt: now, GroupIDs: []int64{1}, GroupStates: map[int64]time.Time{1: now}, AccountStates: map[int64]map[int64]string{1: {7: service.PricingSyncAccountState(&a)}}, Rebuild: &service.PricingSyncRebuild{Complete: true}, Before: []service.ChannelModelPricing{old}, Pricing: []service.ChannelModelPricing{{Platform: "openai", Models: []string{"current"}, AllowAutoPricing: true}}, RemovedModels: []service.PricingSyncDetail{{Kind: "model", Model: "gone", Platform: "openai", Before: &old}}}
			mock.ExpectBegin()
			mock.ExpectQuery(`SELECT config,revision,next_run_at`).WillReturnRows(pricingSyncConfigRow(c))
			mock.ExpectQuery(`SELECT status='running'`).WillReturnRows(sqlmock.NewRows([]string{"allowed", "scope"}).AddRow(true, nil))
			mock.ExpectQuery(`SELECT updated_at,status FROM channels`).WillReturnRows(sqlmock.NewRows([]string{"updated_at", "status"}).AddRow(now, "active"))
			mock.ExpectExec(`UPDATE channels SET restrict_models=TRUE`).WillReturnResult(sqlmock.NewResult(0, 1))
			mock.ExpectQuery(`SELECT id,platform FROM groups`).WillReturnRows(sqlmock.NewRows([]string{"id", "platform"}).AddRow(1, "openai"))
			mock.ExpectQuery(`SELECT ARRAY`).WillReturnRows(sqlmock.NewRows([]string{"same"}).AddRow(true))
			expectPricingSyncRemovalAccounts(mock, now, removalAccountRows().AddRow(1, 7, "openai", "apikey", nil, nil, "active", true, nil, nil, nil, nil, nil))
			mock.ExpectExec(`DELETE FROM channel_model_pricing`).WillReturnResult(sqlmock.NewResult(0, 1))
			mock.ExpectQuery(`INSERT INTO channel_model_pricing`).WillReturnRows(sqlmock.NewRows([]string{"id", "created_at", "updated_at"}).AddRow(101, now, now))
			mock.ExpectExec(`DELETE FROM model_pricing_sync_managed_models`).WithArgs(int64(10), "openai", "gone").WillReturnResult(sqlmock.NewResult(0, 1))
			audit := mock.ExpectExec(`UPDATE model_pricing_sync_runs SET result=jsonb_set`).WithArgs(safePricingRemovalAudit{}, int64(1))
			if auditFails {
				audit.WillReturnError(errors.New("audit unavailable"))
				mock.ExpectRollback()
			} else {
				audit.WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectCommit()
			}
			_, err = (&pricingSyncRepository{db: db}).Apply(context.Background(), plan)
			if auditFails {
				require.ErrorContains(t, err, "audit unavailable")
			} else {
				require.NoError(t, err)
			}
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestPricingSyncRemovalCommitSurvivesCrashBeforeProgressSave(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	raw, err := json.Marshal(service.PricingSyncRun{ID: 1, Details: []service.PricingSyncDetail{{Kind: "model", ChannelID: 10, Platform: "openai", Model: "gone", Status: "planned_remove"}}, ChannelCommits: []service.PricingSyncChannelCommit{{ChannelID: 10, Removed: []service.PricingSyncDetail{{Platform: "openai", Model: "gone"}}}}, Rebuilds: []service.PricingSyncRebuild{{ChannelID: 10, Status: "planned"}}})
	require.NoError(t, err)
	mock.ExpectQuery(`SELECT result,status,finished_at,heartbeat_at`).WithArgs(int64(1)).WillReturnRows(sqlmock.NewRows([]string{"result", "status", "finished_at", "heartbeat_at"}).AddRow(raw, "running", nil, time.Now().Add(-time.Hour)))
	run, err := (&pricingSyncRepository{db: db}).GetRun(context.Background(), 1)
	require.NoError(t, err)
	require.Equal(t, "interrupted", run.Status)
	require.Equal(t, 1, run.Removed)
	require.Equal(t, "removed", run.Details[0].Status)
	require.Equal(t, "saved", run.Rebuilds[0].Status)
	require.NoError(t, mock.ExpectationsWereMet())
}
