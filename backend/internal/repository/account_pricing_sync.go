package repository

import (
	"context"
	"encoding/json"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

// MergePricingSyncModels is fenced by the worker lease, configuration revision
// and account snapshot. It updates only model_mapping and records the change
// atomically; a concurrent credentials edit must never be overwritten.
func (r *accountRepository) MergePricingSyncModels(ctx context.Context, a *service.Account, additions map[string]string, runID, revision int64) error {
	tx, err := r.client.Tx(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	client := tx.Client()
	rows, err := client.QueryContext(ctx, `SELECT revision FROM model_pricing_sync_config WHERE id=1 AND revision=$1 FOR UPDATE`, revision)
	if err != nil {
		return err
	}
	valid := rows.Next()
	_ = rows.Close()
	if !valid {
		return service.ErrPricingSyncConflict
	}
	expected, err := json.Marshal(a.Credentials)
	if err != nil {
		return err
	}
	patch, err := json.Marshal(additions)
	if err != nil {
		return err
	}
	res, err := client.ExecContext(ctx, `UPDATE accounts SET credentials=jsonb_set(COALESCE(credentials,'{}'::jsonb),'{model_mapping}',(CASE WHEN jsonb_typeof(credentials->'model_mapping')='object' THEN credentials->'model_mapping' ELSE '{}'::jsonb END)||$1::jsonb),updated_at=NOW()
WHERE id=$2 AND deleted_at IS NULL AND status='active' AND schedulable=true AND platform=$3 AND type=$4 AND credentials=$5::jsonb
AND (expires_at IS NULL OR expires_at>NOW()) AND (rate_limit_reset_at IS NULL OR rate_limit_reset_at<=NOW()) AND (overload_until IS NULL OR overload_until<=NOW()) AND (temp_unschedulable_until IS NULL OR temp_unschedulable_until<=NOW())
AND EXISTS(SELECT 1 FROM model_pricing_sync_runs WHERE id=$6 AND status='running' AND NOT cancel_requested AND heartbeat_at>=NOW()-INTERVAL '2 minutes')`, string(patch), a.ID, a.Platform, a.Type, string(expected), runID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return service.ErrPricingSyncConflict
	}
	audit, _ := json.Marshal(map[string]any{"account_id": a.ID, "models": additions, "status": "added"})
	_, err = client.ExecContext(ctx, `UPDATE model_pricing_sync_runs SET result=jsonb_set(result,'{range_updates}',COALESCE(result->'range_updates','[]'::jsonb)||jsonb_build_array($1::jsonb)) WHERE id=$2`, string(audit), runID)
	if err != nil {
		return err
	}
	if err := enqueueSchedulerOutbox(ctx, client, service.SchedulerOutboxEventAccountChanged, &a.ID, nil, nil); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	r.syncSchedulerAccountSnapshot(ctx, a.ID)
	return nil
}
