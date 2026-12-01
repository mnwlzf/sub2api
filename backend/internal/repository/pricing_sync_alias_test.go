//go:build unit

package repository

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

func TestPricingSyncAliasRepositoryAllowsDeletedCreator(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	now := time.Now()
	mock.ExpectQuery(`SELECT .* FROM model_pricing_sync_aliases`).WithArgs("", "").WillReturnRows(sqlmock.NewRows([]string{"id", "platform", "source_model", "reference_model", "note", "enabled", "created_by", "created_at", "updated_at", "origin_run_id"}).AddRow(1, "openai", "variant", "reference", "note", true, nil, now, now, nil))
	items, err := (&pricingSyncRepository{db: db}).ListPricingSyncAliases(context.Background(), "", "")
	require.NoError(t, err)
	require.Len(t, items, 1)
	require.Zero(t, items[0].CreatedBy)
	require.Zero(t, items[0].OriginRunID)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestPricingSyncReviewRepositoryAtomicallySavesReviewAndAlias(t *testing.T) {
	for _, conflict := range []bool{false, true} {
		t.Run(map[bool]string{false: "commit", true: "alias conflict rolls back review"}[conflict], func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			defer db.Close()
			mock.ExpectBegin()
			mock.ExpectExec(`INSERT INTO model_pricing_sync_reviews`).WithArgs(int64(5), "openai", "variant", "reference", "approved", "note", int64(7)).WillReturnResult(sqlmock.NewResult(0, 1))
			insert := mock.ExpectExec(`INSERT INTO model_pricing_sync_aliases`).WithArgs("openai", "variant", "reference", "note", int64(7), int64(5))
			if conflict {
				insert.WillReturnError(&pq.Error{Code: "23505"})
				mock.ExpectRollback()
			} else {
				insert.WillReturnResult(sqlmock.NewResult(1, 1))
				mock.ExpectCommit()
			}
			review := service.PricingSyncReview{RunID: 5, Platform: "openai", SourceModel: "variant", ReferenceModel: "reference", Decision: "approved", Note: "note", ReviewedBy: 7}
			alias := &service.PricingSyncAlias{Platform: "openai", SourceModel: "variant", ReferenceModel: "reference", Note: "note", CreatedBy: 7, OriginRunID: 5}
			err = (&pricingSyncRepository{db: db}).ReviewPricingSyncSuggestion(context.Background(), review, alias)
			if conflict {
				require.ErrorContains(t, err, "PRICING_ALIAS_EXISTS")
			} else {
				require.NoError(t, err)
			}
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestPricingSyncReviewRepositoryRejectsRepeatedReview(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	mock.ExpectBegin()
	mock.ExpectExec(`INSERT INTO model_pricing_sync_reviews`).WillReturnError(&pq.Error{Code: "23505"})
	mock.ExpectRollback()
	err = (&pricingSyncRepository{db: db}).ReviewPricingSyncSuggestion(context.Background(), service.PricingSyncReview{RunID: 5, Decision: "rejected"}, nil)
	require.ErrorContains(t, err, "PRICING_REVIEW_EXISTS")
	require.NoError(t, mock.ExpectationsWereMet())
}
