//go:build unit

package repository

import (
	"context"
	"testing"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"github.com/DATA-DOG/go-sqlmock"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestPricingSyncRangeMergeFencedAndAuditedAtomically(t *testing.T) {
	for _, tc := range []struct {
		name          string
		revisionValid bool
		affected      int64
		wantError     bool
	}{{"success", true, 1, false}, {"config changed", false, 0, true}, {"credentials changed or run stopped", true, 0, true}} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			client := dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, db)))
			defer client.Close()
			repo := newAccountRepositoryWithSQL(client, db, nil)
			mock.ExpectBegin()
			rows := sqlmock.NewRows([]string{"revision"})
			if tc.revisionValid {
				rows.AddRow(int64(2))
			}
			mock.ExpectQuery("SELECT revision FROM model_pricing_sync_config").WithArgs(int64(2)).WillReturnRows(rows)
			if tc.revisionValid {
				mock.ExpectExec("UPDATE accounts SET credentials=jsonb_set").WithArgs(`{"new-model":"new-model"}`, int64(7), "deepseek", "apikey", `{"model_mapping":{"old":"old"}}`, int64(8)).WillReturnResult(sqlmock.NewResult(0, tc.affected))
			}
			if tc.wantError {
				mock.ExpectRollback()
			} else {
				mock.ExpectExec("UPDATE model_pricing_sync_runs SET result=jsonb_set").WithArgs(sqlmock.AnyArg(), int64(8)).WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectExec("INSERT INTO scheduler_outbox").WithArgs(service.SchedulerOutboxEventAccountChanged, int64(7), nil, nil, sqlmock.AnyArg()).WillReturnResult(sqlmock.NewResult(1, 1))
				mock.ExpectCommit()
			}
			err = repo.MergePricingSyncModels(context.Background(), &service.Account{ID: 7, Platform: "deepseek", Type: "apikey", Credentials: map[string]any{"model_mapping": map[string]any{"old": "old"}}}, map[string]string{"new-model": "new-model"}, 8, 2)
			if tc.wantError {
				require.ErrorIs(t, err, service.ErrPricingSyncConflict)
			} else {
				require.NoError(t, err)
			}
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestPricingSyncRangePruneRequiresUnchangedCredentialsAndOwnership(t *testing.T) {
	for _, affected := range []int64{0, 1} {
		t.Run(map[int64]string{0: "changed", 1: "removed"}[affected], func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			client := dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, db)))
			defer client.Close()
			repo := newAccountRepositoryWithSQL(client, db, nil)
			mock.ExpectBegin()
			mock.ExpectQuery("SELECT revision FROM model_pricing_sync_config").WithArgs(int64(2)).WillReturnRows(sqlmock.NewRows([]string{"revision"}).AddRow(2))
			// SQL checks both exact credentials and the owned mapping values before
			// removal; a changed value produces zero rows and rolls back the audit.
			mock.ExpectExec(`UPDATE accounts SET credentials=jsonb_set.*extra->'pricing_sync_managed_models' @>`).WithArgs(sqlmock.AnyArg(), int64(7), `{"model_mapping":{"gone":"gone","manual":"manual"}}`, `{"gone":"gone"}`, int64(8), int64(2), "deepseek", "apikey", nil).WillReturnResult(sqlmock.NewResult(0, affected))
			if affected == 0 {
				mock.ExpectRollback()
			} else {
				mock.ExpectExec("UPDATE model_pricing_sync_runs SET result=jsonb_set").WithArgs(sqlmock.AnyArg(), int64(8)).WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectExec("INSERT INTO scheduler_outbox").WillReturnResult(sqlmock.NewResult(1, 1))
				mock.ExpectCommit()
			}
			err = repo.PrunePricingSyncModels(context.Background(), &service.Account{ID: 7, Platform: "deepseek", Type: "apikey", Credentials: map[string]any{"model_mapping": map[string]any{"gone": "gone", "manual": "manual"}}, Extra: map[string]any{service.PricingSyncManagedRangeKey: map[string]any{"gone": "gone"}}}, map[string]string{"gone": "gone"}, 8, 2)
			if affected == 0 {
				require.ErrorIs(t, err, service.ErrPricingSyncConflict)
			} else {
				require.NoError(t, err)
			}
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}
