package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
)

func checkPricingSyncRemovalSnapshot(ctx context.Context, tx *sql.Tx, plan service.PricingSyncApply) error {
	if plan.Rebuild == nil || !plan.Rebuild.Complete || len(plan.AccountStates) != len(plan.GroupIDs) {
		return service.ErrPricingSyncConflict
	}
	// Prevent membership phantoms until price replacement commits. Row locks on
	// accounts alone do not prevent another account being added to this group.
	if _, err := tx.ExecContext(ctx, `SET LOCAL lock_timeout = '5s'`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `LOCK TABLE account_groups IN SHARE MODE`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `LOCK TABLE channel_groups IN SHARE MODE`); err != nil {
		return err
	}
	var sameGroups bool
	if err := tx.QueryRowContext(ctx, `SELECT ARRAY(SELECT group_id FROM channel_groups WHERE channel_id=$1 ORDER BY group_id)=ARRAY(SELECT unnest($2::bigint[]) ORDER BY 1)`, plan.ChannelID, pq.Array(plan.GroupIDs)).Scan(&sameGroups); err != nil {
		return err
	}
	if !sameGroups {
		return service.ErrPricingSyncConflict
	}
	for _, groupID := range plan.GroupIDs {
		var updated time.Time
		if err := tx.QueryRowContext(ctx, `SELECT updated_at FROM groups WHERE id=$1 FOR SHARE`, groupID).Scan(&updated); err != nil {
			return err
		}
		if !updated.Equal(plan.GroupStates[groupID]) {
			return service.ErrPricingSyncConflict
		}
	}
	rows, err := tx.QueryContext(ctx, `SELECT ag.group_id,a.id,a.platform,a.type,a.credentials,a.extra,a.status,a.schedulable,a.proxy_id,a.expires_at,a.rate_limit_reset_at,a.overload_until,a.temp_unschedulable_until
FROM accounts a JOIN account_groups ag ON ag.account_id=a.id
WHERE ag.group_id=ANY($1) AND a.deleted_at IS NULL ORDER BY a.id,ag.group_id FOR UPDATE OF a`, pq.Array(plan.GroupIDs))
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	seen := map[int64]int{}
	for rows.Next() {
		var groupID int64
		var a service.Account
		var credentials, extra []byte
		var proxy sql.NullInt64
		if err := rows.Scan(&groupID, &a.ID, &a.Platform, &a.Type, &credentials, &extra, &a.Status, &a.Schedulable, &proxy, &a.ExpiresAt, &a.RateLimitResetAt, &a.OverloadUntil, &a.TempUnschedulableUntil); err != nil {
			return err
		}
		if len(credentials) > 0 {
			if err = json.Unmarshal(credentials, &a.Credentials); err != nil {
				return err
			}
		}
		if len(extra) > 0 {
			if err = json.Unmarshal(extra, &a.Extra); err != nil {
				return err
			}
		}
		if proxy.Valid {
			a.ProxyID = &proxy.Int64
		}
		if plan.AccountStates[groupID][a.ID] != service.PricingSyncAccountState(&a) {
			return service.ErrPricingSyncConflict
		}
		seen[groupID]++
	}
	if err = rows.Err(); err != nil {
		return err
	}
	for _, groupID := range plan.GroupIDs {
		if seen[groupID] != len(plan.AccountStates[groupID]) || seen[groupID] == 0 {
			return service.ErrPricingSyncConflict
		}
	}
	return nil
}

func recordPricingSyncRemoval(ctx context.Context, tx *sql.Tx, channelID int64, plan service.PricingSyncApply) error {
	for _, d := range plan.RemovedModels {
		if _, err := tx.ExecContext(ctx, `DELETE FROM model_pricing_sync_managed_models WHERE channel_id=$1 AND platform=$2 AND model=$3`, channelID, d.Platform, strings.ToLower(strings.TrimSpace(d.Model))); err != nil {
			return err
		}
	}
	commit := service.PricingSyncChannelCommit{ChannelID: channelID, At: time.Now().UTC(), Before: plan.Before, After: plan.Pricing, Removed: plan.RemovedModels, Rebuild: plan.Rebuild}
	rebuild := *plan.Rebuild
	rebuild.Status = "saved"
	commit.Rebuild = &rebuild
	for i := range commit.Removed {
		commit.Removed[i].Status = "removed"
	}
	raw, err := json.Marshal(commit)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE model_pricing_sync_runs SET result=jsonb_set(result,'{channel_commits}',COALESCE(result->'channel_commits','[]'::jsonb)||jsonb_build_array($1::jsonb)) WHERE id=$2`, string(raw), plan.RunID)
	return err
}
